import { Module } from '@nestjs/common';
import { ConfigModule } from '@nestjs/config';
import { LlmModule } from './llm/llm.module';
import { UsageModule } from './usage/usage.module';

@Module({
  imports: [ConfigModule.forRoot({ isGlobal: true }), LlmModule, UsageModule],
})
export class AppModule {}
