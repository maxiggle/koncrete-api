import { ApiProperty, ApiPropertyOptional } from '@nestjs/swagger';

export class ChatMessageDto {
  @ApiProperty({
    description: 'The role of the messages author (system, user, assistant, tool)',
    example: 'user',
  })
  role: string;

  @ApiProperty({
    description: 'The contents of the message',
    example: 'Explain quantum computing in simple terms.',
  })
  content: any;

  @ApiPropertyOptional({
    description: 'An optional name for the participant',
    example: 'Alice',
  })
  name?: string;
}

export class CompletionDto {
  @ApiPropertyOptional({
    description: 'ID of the model to use (e.g. nvidia/nemotron-3.5-lightning:free, meta-llama/llama-3.3-70b-instruct)',
    example: 'nvidia/nemotron-3.5-lightning:free',
  })
  model?: string;

  @ApiPropertyOptional({
    description: 'A list of messages comprising the conversation so far',
    type: [ChatMessageDto],
  })
  messages?: ChatMessageDto[];

  @ApiPropertyOptional({
    description: 'The prompt to generate completions for (legacy text completions)',
    example: 'Once upon a time',
  })
  prompt?: string | string[];

  @ApiPropertyOptional({
    description: 'The maximum number of tokens to generate in the completion',
    example: 500,
  })
  max_tokens?: number;

  @ApiPropertyOptional({
    description: 'Sampling temperature between 0 and 2',
    example: 0.7,
  })
  temperature?: number;

  @ApiPropertyOptional({
    description: 'If set, partial message deltas will be sent as Server-Sent Events (SSE)',
    example: false,
  })
  stream?: boolean;
}
