import { Test, TestingModule } from '@nestjs/testing';
import { ConfigService } from '@nestjs/config';
import { LlmService } from './llm.service';
import { UsageService } from '../usage/usage.service';
import { Response } from 'express';

describe('LlmService', () => {
  let service: LlmService;

  beforeEach(async () => {
    const module: TestingModule = await Test.createTestingModule({
      providers: [
        LlmService,
        {
          provide: ConfigService,
          useValue: {
            get: (key: string, defaultVal: any) => {
              if (key === 'MOCK_MODE') return 'true';
              return defaultVal;
            },
          },
        },
        {
          provide: UsageService,
          useValue: {
            recordUsage: jest.fn().mockResolvedValue(undefined),
            getBudget: jest.fn().mockResolvedValue({ monthlyBudget: 1000000, usedTokens: 0, remainingTokens: 1000000 }),
          },
        },
      ],
    }).compile();

    service = module.get<LlmService>(LlmService);
  });

  it('should be defined', () => {
    expect(service).toBeDefined();
  });

  it('should return mock chat completion in mock mode', async () => {
    const mockRes = {
      setHeader: jest.fn(),
      status: jest.fn().mockReturnThis(),
      json: jest.fn().mockImplementation((data) => data),
    } as unknown as Response;

    const result = await service.handleChatCompletion(
      {
        model: 'nvidia/nemotron-3.5-lightning:free',
        messages: [{ role: 'user', content: 'Hello!' }],
      },
      'test_api_key',
      'req-123',
      mockRes,
    );

    expect(result).toBeDefined();
    expect(result.choices[0].message.role).toBe('assistant');
    expect(result.usage.total_tokens).toBeGreaterThan(0);
  });
});
