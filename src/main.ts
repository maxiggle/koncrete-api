import { NestFactory } from '@nestjs/core';
import { DocumentBuilder, SwaggerModule } from '@nestjs/swagger';
import { AppModule } from './app.module';

async function bootstrap() {
  const app = await NestFactory.create(AppModule);

  // Enable CORS for frontend clients & Swagger UI
  app.enableCors();

  // Configure OpenAPI / Swagger Documentation
  const config = new DocumentBuilder()
    .setTitle('Koncrete AI Developer Gateway API')
    .setDescription(
      'Token-aware AI Gateway with Nigerian NIN/PII sanitization, TPM rate limiting, and OpenRouter upstream proxy.',
    )
    .setVersion('1.0.0')
    .addServer('http://host.docker.internal:8085', 'Go Middleware Gateway')
    .addServer('http://localhost:8085', 'Local Go Middleware Gateway')
    .addBearerAuth(
      {
        type: 'http',
        scheme: 'bearer',
        bearerFormat: 'API Key',
        description: 'Enter your Tyk developer API key (e.g. koc_live_...)',
      },
      'bearer',
    )
    .addTag(
      'AI Completions',
      'OpenRouter LLM chat and text completion endpoints',
    )
    .addTag(
      'Usage & Observability',
      'Developer token budgets and Prometheus metrics',
    )
    .build();

  const document = SwaggerModule.createDocument(app, config);
  SwaggerModule.setup('docs', app, document, {
    customSiteTitle: 'Koncrete AI API Documentation',
  });

  const port = process.env.PORT ?? 3000;
  await app.listen(port);
  console.log(`🚀 NestJS AI Service running on http://0.0.0.0:${port}`);
  console.log(
    `📖 OpenAPI Interactive Docs available at http://0.0.0.0:${port}/docs`,
  );
}
bootstrap();
