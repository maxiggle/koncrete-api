import { Injectable, Logger, HttpException, HttpStatus } from '@nestjs/common';
import { ConfigService } from '@nestjs/config';
import type { Response } from 'express';
import { randomUUID } from 'crypto';
import { UsageService } from '../usage/usage.service';
import { CompletionDto } from './dto/completion.dto';

@Injectable()
export class LlmService {
  private readonly logger = new Logger(LlmService.name);
  private readonly openRouterBaseUrl: string;
  private readonly openRouterApiKey: string;
  private readonly defaultModel: string;
  private readonly mockMode: boolean;

  constructor(
    private readonly configService: ConfigService,
    private readonly usageService: UsageService,
  ) {
    this.openRouterBaseUrl = this.configService.get<string>(
      'OPENROUTER_BASE_URL',
      'https://openrouter.ai/api/v1',
    );
    this.openRouterApiKey = this.configService.get<string>(
      'OPENROUTER_API_KEY',
      '',
    );
    this.defaultModel = this.configService.get<string>('DEFAULT_MODEL', '');
    this.mockMode =
      this.configService.get<string>('MOCK_MODE', 'false') === 'true';
  }

  async handleChatCompletion(
    dto: CompletionDto,
    apiKeyId: string,
    requestId: string,
    res: Response,
  ): Promise<any> {
    const startTime = Date.now();
    const model = dto.model || this.defaultModel;
    const isStream = Boolean(dto.stream);

    if (this.mockMode || !this.openRouterApiKey) {
      return this.handleMockResponse(
        dto,
        model,
        apiKeyId,
        requestId,
        startTime,
        res,
      );
    }

    if (isStream) {
      return this.handleStreamCompletion(
        dto,
        model,
        apiKeyId,
        requestId,
        startTime,
        res,
      );
    }

    return this.handleStandardCompletion(
      dto,
      model,
      apiKeyId,
      requestId,
      startTime,
      res,
    );
  }

  private async handleStandardCompletion(
    dto: CompletionDto,
    model: string,
    apiKeyId: string,
    requestId: string,
    startTime: number,
    res: Response,
  ): Promise<any> {
    try {
      const response = await fetch(
        `${this.openRouterBaseUrl}/chat/completions`,
        {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            Authorization: `Bearer ${this.openRouterApiKey}`,
            'HTTP-Referer': 'https://koncrete.ai',
            'X-Title': 'Koncrete AI Gateway',
          },
          body: JSON.stringify({ ...dto, model }),
        },
      );

      const latencyMs = Date.now() - startTime;
      const data: any = await response.json();

      const promptTokens =
        data.usage?.prompt_tokens ?? this.estimateTokens(dto);
      const completionTokens = data.usage?.completion_tokens ?? 25;
      const totalTokens = promptTokens + completionTokens;

      await this.usageService.recordUsage({
        requestId,
        apiKeyId,
        model,
        promptTokens,
        completionTokens,
        totalTokens,
        latencyMs,
        statusCode: response.status,
        isStream: false,
      });

      res.setHeader('X-Request-ID', requestId);
      return res.status(response.status).json(data);
    } catch (err: any) {
      this.logger.error(`OpenRouter upstream error: ${err.message}`);
      throw new HttpException(
        {
          error: {
            message: `Upstream error: ${err.message}`,
            type: 'upstream_error',
          },
        },
        HttpStatus.BAD_GATEWAY,
      );
    }
  }

  private async handleStreamCompletion(
    dto: CompletionDto,
    model: string,
    apiKeyId: string,
    requestId: string,
    startTime: number,
    res: Response,
  ): Promise<void> {
    try {
      const response = await fetch(
        `${this.openRouterBaseUrl}/chat/completions`,
        {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            Authorization: `Bearer ${this.openRouterApiKey}`,
            'HTTP-Referer': 'https://koncrete.ai',
            'X-Title': 'Koncrete AI Gateway',
          },
          body: JSON.stringify({ ...dto, model, stream: true }),
        },
      );

      if (!response.ok || !response.body) {
        const errorText = await response.text();
        res.status(response.status).send(errorText);
        return;
      }

      res.setHeader('Content-Type', 'text/event-stream');
      res.setHeader('Cache-Control', 'no-cache');
      res.setHeader('Connection', 'keep-alive');
      res.setHeader('X-Request-ID', requestId);

      const reader = response.body.getReader();
      const decoder = new TextDecoder();
      let completionTokens = 0;
      let promptTokens = this.estimateTokens(dto);

      while (true) {
        const { done, value } = await reader.read();
        if (done) break;

        const chunk = decoder.decode(value, { stream: true });
        res.write(chunk);

        const lines = chunk.split('\n');
        for (const line of lines) {
          if (line.startsWith('data: ') && !line.includes('[DONE]')) {
            completionTokens++;
          }
        }
      }

      res.end();

      const latencyMs = Date.now() - startTime;
      await this.usageService.recordUsage({
        requestId,
        apiKeyId,
        model,
        promptTokens,
        completionTokens,
        totalTokens: promptTokens + completionTokens,
        latencyMs,
        statusCode: 200,
        isStream: true,
      });
    } catch (err: any) {
      this.logger.error(`Stream error: ${err.message}`);
      if (!res.headersSent) {
        res
          .status(502)
          .json({ error: { message: err.message, type: 'stream_error' } });
      }
    }
  }

  private async handleMockResponse(
    dto: CompletionDto,
    model: string,
    apiKeyId: string,
    requestId: string,
    startTime: number,
    res: Response,
  ): Promise<any> {
    const promptTokens = this.estimateTokens(dto);
    const completionTokens = 32;
    const totalTokens = promptTokens + completionTokens;
    const latencyMs = Date.now() - startTime;

    const mockResponse = {
      id: `chatcmpl-${randomUUID().substring(0, 8)}`,
      object: 'chat.completion',
      created: Math.floor(Date.now() / 1000),
      model,
      choices: [
        {
          index: 0,
          message: {
            role: 'assistant',
            content:
              'Hello! This is a successful response from Koncrete AI Gateway via NestJS with automated usage tracking and token metrics.',
          },
          finish_reason: 'stop',
        },
      ],
      usage: {
        prompt_tokens: promptTokens,
        completion_tokens: completionTokens,
        total_tokens: totalTokens,
      },
    };

    await this.usageService.recordUsage({
      requestId,
      apiKeyId,
      model,
      promptTokens,
      completionTokens,
      totalTokens,
      latencyMs,
      statusCode: 200,
      isStream: false,
    });

    res.setHeader('X-Request-ID', requestId);
    return res.status(200).json(mockResponse);
  }

  private estimateTokens(dto: CompletionDto): number {
    let text = '';
    if (dto.messages && Array.isArray(dto.messages)) {
      text = dto.messages
        .map(
          (m) =>
            `${m.role}: ${typeof m.content === 'string' ? m.content : JSON.stringify(m.content)}`,
        )
        .join('\n');
    } else if (typeof dto.prompt === 'string') {
      text = dto.prompt;
    }
    return Math.max(1, Math.ceil(text.length / 4));
  }
}
