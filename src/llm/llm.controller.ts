import { Body, Controller, Headers, HttpCode, Post, Req, Res } from '@nestjs/common';
import { ApiBearerAuth, ApiHeader, ApiOperation, ApiResponse, ApiTags } from '@nestjs/swagger';
import type { Request, Response } from 'express';
import { randomUUID } from 'crypto';
import { LlmService } from './llm.service';
import { CompletionDto } from './dto/completion.dto';

@ApiTags('AI Completions')
@ApiBearerAuth()
@Controller()
export class LlmController {
  constructor(private readonly llmService: LlmService) {}

  @Post(['v1/chat/completions', 'chat/completions'])
  @HttpCode(200)
  @ApiOperation({
    summary: 'Creates a model response for the given chat conversation',
    description:
      'Proxies request to OpenRouter with automatic Nigerian NIN/PII sanitization and token-aware rate limiting.',
  })
  @ApiHeader({
    name: 'X-PII-Policy',
    description: 'PII handling mode: REDACT (default), BLOCK (returns 422), or AUDIT',
    required: false,
    example: 'REDACT',
  })
  @ApiResponse({ status: 200, description: 'Successful chat completion response' })
  @ApiResponse({ status: 401, description: 'Missing or unauthorized developer API Key' })
  @ApiResponse({ status: 422, description: 'Prompt blocked due to sensitive PII/NIN policy' })
  @ApiResponse({ status: 429, description: 'Developer Token-per-Minute or monthly budget exceeded' })
  async chatCompletions(
    @Body() dto: CompletionDto,
    @Headers('authorization') authHeader: string,
    @Headers('x-api-key') apiKeyHeader: string,
    @Headers('x-request-id') reqIdHeader: string,
    @Req() req: Request,
    @Res() res: Response,
  ) {
    const apiKey = authHeader ? authHeader.replace(/^Bearer\s+/i, '') : apiKeyHeader || 'anonymous';
    const requestId = reqIdHeader || randomUUID();
    return this.llmService.handleChatCompletion(dto, apiKey, requestId, res);
  }

  @Post(['v1/completions', 'completions'])
  @HttpCode(200)
  @ApiOperation({
    summary: 'Creates a completion for the provided prompt and parameters (legacy)',
  })
  @ApiResponse({ status: 200, description: 'Successful completion response' })
  async completions(
    @Body() dto: CompletionDto,
    @Headers('authorization') authHeader: string,
    @Headers('x-api-key') apiKeyHeader: string,
    @Headers('x-request-id') reqIdHeader: string,
    @Req() req: Request,
    @Res() res: Response,
  ) {
    const apiKey = authHeader ? authHeader.replace(/^Bearer\s+/i, '') : apiKeyHeader || 'anonymous';
    const requestId = reqIdHeader || randomUUID();
    return this.llmService.handleChatCompletion(dto, apiKey, requestId, res);
  }
}
