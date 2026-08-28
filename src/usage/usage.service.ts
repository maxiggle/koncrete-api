import { Injectable, Logger, OnModuleInit, OnModuleDestroy } from '@nestjs/common';
import { ConfigService } from '@nestjs/config';
import { Pool } from 'pg';
import * as client from 'prom-client';
import { randomUUID } from 'crypto';

export interface UsageRecord {
  requestId: string;
  apiKeyId: string;
  userId?: string;
  orgId?: string;
  model: string;
  promptTokens: number;
  completionTokens: number;
  totalTokens: number;
  latencyMs: number;
  costUsd?: number;
  piiDetectedCount?: number;
  statusCode: number;
  isStream: boolean;
}

@Injectable()
export class UsageService implements OnModuleInit, OnModuleDestroy {
  private readonly logger = new Logger(UsageService.name);
  private pool: Pool | null = null;
  private readonly register: client.Registry;

  // Prometheus Metrics
  public readonly requestsTotal: client.Counter<string>;
  public readonly tokensConsumedTotal: client.Counter<string>;
  public readonly requestDurationSeconds: client.Histogram<string>;
  public readonly costEstimatedDollars: client.Counter<string>;

  constructor(private readonly configService: ConfigService) {
    this.register = new client.Registry();
    client.collectDefaultMetrics({ register: this.register });

    this.requestsTotal = new client.Counter({
      name: 'llm_requests_total',
      help: 'Total number of LLM completion requests processed',
      labelNames: ['model', 'status_code', 'tier'],
      registers: [this.register],
    });

    this.tokensConsumedTotal = new client.Counter({
      name: 'llm_tokens_consumed_total',
      help: 'Total tokens consumed across prompts and completions',
      labelNames: ['token_type', 'model', 'api_key_id'],
      registers: [this.register],
    });

    this.requestDurationSeconds = new client.Histogram({
      name: 'llm_request_duration_seconds',
      help: 'Latency of LLM requests in seconds',
      labelNames: ['model', 'status_code'],
      buckets: [0.1, 0.25, 0.5, 1.0, 2.0, 5.0, 10.0, 30.0, 60.0],
      registers: [this.register],
    });

    this.costEstimatedDollars = new client.Counter({
      name: 'llm_cost_estimated_dollars_total',
      help: 'Estimated cost in USD for LLM usage',
      labelNames: ['model', 'api_key_id'],
      registers: [this.register],
    });
  }

  async onModuleInit() {
    const connectionString = this.configService.get<string>(
      'DATABASE_URL',
      'postgres://postgres:postgres@localhost:5432/koncrete?sslmode=disable',
    );

    try {
      this.pool = new Pool({
        connectionString,
        max: 10,
        idleTimeoutMillis: 30000,
        connectionTimeoutMillis: 2000,
      });

      const clientConn = await this.pool.connect();
      clientConn.release();
      this.logger.log(' Connected to PostgreSQL for usage logging.');
    } catch (err: any) {
      this.logger.warn(` PostgreSQL not reachable (${err.message}). Usage logs will operate in in-memory mode.`);
      this.pool = null;
    }
  }

  async onModuleDestroy() {
    if (this.pool) {
      await this.pool.end();
    }
  }

  calculateCost(model: string, promptTokens: number, completionTokens: number): number {
    if (model.endsWith(':free')) {
      return 0.0;
    }
    // Default pricing approximation (e.g. $5 / 1M prompt, $15 / 1M completion)
    const promptCost = promptTokens * 0.000005;
    const completionCost = completionTokens * 0.000015;
    return Number((promptCost + completionCost).toFixed(6));
  }

  async recordUsage(record: UsageRecord): Promise<void> {
    const costUsd = record.costUsd ?? this.calculateCost(record.model, record.promptTokens, record.completionTokens);
    const statusStr = record.statusCode.toString();

    this.requestsTotal.labels({ model: record.model, status_code: statusStr, tier: 'free' }).inc();
    this.requestDurationSeconds.labels({ model: record.model, status_code: statusStr }).observe(record.latencyMs / 1000);
    this.tokensConsumedTotal.labels({ token_type: 'prompt', model: record.model, api_key_id: record.apiKeyId }).inc(record.promptTokens);
    this.tokensConsumedTotal.labels({ token_type: 'completion', model: record.model, api_key_id: record.apiKeyId }).inc(record.completionTokens);

    if (costUsd > 0) {
      this.costEstimatedDollars.labels({ model: record.model, api_key_id: record.apiKeyId }).inc(costUsd);
    }

    if (this.pool) {
      const query = `
        INSERT INTO usage_logs (
          id, request_id, api_key_id, user_id, org_id, model,
          prompt_tokens, completion_tokens, total_tokens, latency_ms,
          cost_usd, pii_detected_count, status_code, is_stream, created_at
        ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, NOW())
      `;
      const values = [
        randomUUID(),
        record.requestId,
        record.apiKeyId,
        record.userId || record.apiKeyId,
        record.orgId || 'default',
        record.model,
        record.promptTokens,
        record.completionTokens,
        record.totalTokens,
        record.latencyMs,
        costUsd,
        record.piiDetectedCount || 0,
        record.statusCode,
        record.isStream,
      ];

      this.pool.query(query, values).catch((err) => {
        this.logger.error(`Failed to insert usage log for request ${record.requestId}: ${err.message}`);
      });
    }
  }

  async getMetrics(): Promise<string> {
    return this.register.metrics();
  }

  async getBudget(apiKey: string): Promise<{ monthlyBudget: number; usedTokens: number; remainingTokens: number }> {
    const defaultMonthlyBudget = 1000000;
    if (!this.pool) {
      return { monthlyBudget: defaultMonthlyBudget, usedTokens: 0, remainingTokens: defaultMonthlyBudget };
    }

    try {
      const res = await this.pool.query(
        `SELECT COALESCE(SUM(total_tokens), 0) AS used_tokens 
         FROM usage_logs 
         WHERE api_key_id = $1 
           AND created_at >= date_trunc('month', CURRENT_TIMESTAMP)`,
        [apiKey],
      );
      const used = Number(res.rows[0]?.used_tokens || 0);
      return {
        monthlyBudget: defaultMonthlyBudget,
        usedTokens: used,
        remainingTokens: Math.max(0, defaultMonthlyBudget - used),
      };
    } catch (err: any) {
      this.logger.warn(`Could not query budget for key ${apiKey}: ${err.message}`);
      return { monthlyBudget: defaultMonthlyBudget, usedTokens: 0, remainingTokens: defaultMonthlyBudget };
    }
  }
}
