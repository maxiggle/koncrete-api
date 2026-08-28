import { Module } from '@nestjs/common';
import { ConfigModule } from '@nestjs/config';
import { UsageService } from './usage.service';
import { UsageController } from './usage.controller';

@Module({
  imports: [ConfigModule],
  controllers: [UsageController],
  providers: [UsageService],
  exports: [UsageService],
})
export class UsageModule {}
