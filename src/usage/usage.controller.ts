import { Controller, Get, Headers, Res } from '@nestjs/common';
import { ApiBearerAuth, ApiOperation, ApiResponse, ApiTags } from '@nestjs/swagger';
import type { Response } from 'express';
import { UsageService } from './usage.service';

@ApiTags('Usage & Observability')
@Controller()
export class UsageController {
  constructor(private readonly usageService: UsageService) {}

  @Get('metrics')
  @ApiOperation({ summary: 'Prometheus metrics endpoint for Grafana/Prometheus scraper' })
  @ApiResponse({ status: 200, description: 'Prometheus plain text formatted metrics' })
  async getMetrics(@Res() res: Response) {
    const metrics = await this.usageService.getMetrics();
    res.setHeader('Content-Type', 'text/plain; version=0.0.4');
    return res.send(metrics);
  }

  @Get('api/v1/budget')
  @ApiBearerAuth()
  @ApiOperation({ summary: 'Queries developer remaining token budget and monthly consumption' })
  @ApiResponse({
    status: 200,
    description: 'Current token budget status',
    schema: {
      example: {
        monthlyBudget: 1000000,
        usedTokens: 42000,
        remainingTokens: 958000,
      },
    },
  })
  async getBudget(@Headers('authorization') authHeader: string) {
    const apiKey = authHeader ? authHeader.replace(/^Bearer\s+/i, '') : 'anonymous';
    return this.usageService.getBudget(apiKey);
  }
}
