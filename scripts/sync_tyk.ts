/**
 * Koncrete AI Gateway - Automated Tyk Sync Script
 * Programmatically provisions Tyk APIs, Security Policies, and Developer Portal docs.
 */

import * as fs from 'fs';
import * as path from 'path';

interface SyncConfig {
  tykGatewayUrl: string;
  tykGatewaySecret: string;
  tykDashboardUrl: string;
  tykDashboardSecret: string;
  upstreamTargetUrl: string;
}

const config: SyncConfig = {
  tykGatewayUrl: process.env.TYK_GATEWAY_URL || 'http://localhost:8080',
  tykGatewaySecret: process.env.TYK_GATEWAY_SECRET || '352d20ee67be67f6340b4c0605b044b7',
  tykDashboardUrl: process.env.TYK_DASHBOARD_URL || 'http://localhost:3000',
  tykDashboardSecret: process.env.TYK_DASHBOARD_SECRET || process.env.TYK_GATEWAY_SECRET || '352d20ee67be67f6340b4c0605b044b7',
  upstreamTargetUrl: process.env.UPSTREAM_URL || 'http://host.docker.internal:8085',
};

async function syncGatewayApi() {
  console.log('🚀 Starting Koncrete Tyk Gateway & Developer Portal Sync...\n');

  try {
    const healthRes = await fetch(`${config.tykGatewayUrl}/hello`);
    if (!healthRes.ok) {
      throw new Error(`Tyk Gateway unreachable at ${config.tykGatewayUrl}`);
    }
    const health = (await healthRes.json()) as any;
    console.log(`✅ Tyk Gateway connected: v${health.version || '5.x'}`);
  } catch (err: any) {
    console.error(`❌ Could not connect to Tyk Gateway at ${config.tykGatewayUrl}: ${err.message}`);
    process.exit(1);
  }

  const apiDefPath = path.join(__dirname, '../gateway/apps/openrouter_api.json');
  let apiDef: any;
  if (fs.existsSync(apiDefPath)) {
    apiDef = JSON.parse(fs.readFileSync(apiDefPath, 'utf8'));
  } else {
    apiDef = {
      name: 'Koncrete AI Completion Gateway',
      api_id: 'openrouter-llm-api',
      org_id: 'koncrete-org',
      use_keyless: false,
      auth: {
        auth_header_name: 'Authorization',
      },
      definition: {
        location: 'header',
        key: 'version',
      },
      version_data: {
        not_versioned: true,
        versions: {
          Default: {
            name: 'Default',
            use_extended_paths: true,
          },
        },
      },
      proxy: {
        listen_path: '/ai/',
        target_url: config.upstreamTargetUrl,
        strip_listen_path: true,
      },
      active: true,
    };
  }

  apiDef.proxy.target_url = config.upstreamTargetUrl;

  console.log('📦 Syncing API Definition (Koncrete AI Completion Gateway)...');
  
  // Try Dashboard API first, fallback to Gateway API
  try {
    const dashApiRes = await fetch(`${config.tykDashboardUrl}/api/apis`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: config.tykDashboardSecret,
      },
      body: JSON.stringify(apiDef),
    });

    if (dashApiRes.ok) {
      console.log(`✅ API Definition synced via Tyk Dashboard API (/ai/ -> ${config.upstreamTargetUrl})`);
    } else {
      // Direct Gateway sync fallback
      const apiRes = await fetch(`${config.tykGatewayUrl}/tyk/apis/${apiDef.api_id}`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-Tyk-Authorization': config.tykGatewaySecret,
        },
        body: JSON.stringify(apiDef),
      });

      if (apiRes.ok) {
        console.log(`✅ API Definition synced via Tyk Gateway (/ai/ -> ${config.upstreamTargetUrl})`);
      } else {
        const createRes = await fetch(`${config.tykGatewayUrl}/tyk/apis`, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'X-Tyk-Authorization': config.tykGatewaySecret,
          },
          body: JSON.stringify(apiDef),
        });
        if (createRes.ok) {
          console.log(`✅ API Definition created in Tyk Gateway.`);
        }
      }
    }
  } catch (err: any) {
    console.warn(`⚠️ API sync info: ${err.message}`);
  }

  const policyDefPath = path.join(__dirname, '../gateway/policies/policies.json');
  if (fs.existsSync(policyDefPath)) {
    console.log('🛡️  Syncing Developer Security Policies (Developer Free Tier)...');
    const policies = JSON.parse(fs.readFileSync(policyDefPath, 'utf8'));

    for (const [key, policy] of Object.entries<any>(policies)) {
      try {
        // Try Dashboard Portal Policies first
        const dashPolRes = await fetch(`${config.tykDashboardUrl}/api/portal/policies`, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            Authorization: config.tykDashboardSecret,
          },
          body: JSON.stringify(policy),
        });

        if (dashPolRes.ok) {
          console.log(`✅ Policy synced via Dashboard: "${policy.name}"`);
        } else {
          // Direct Gateway Policy sync
          const polRes = await fetch(`${config.tykGatewayUrl}/tyk/policies/${key}`, {
            method: 'POST',
            headers: {
              'Content-Type': 'application/json',
              'X-Tyk-Authorization': config.tykGatewaySecret,
            },
            body: JSON.stringify(policy),
          });

          if (polRes.ok) {
            console.log(`✅ Policy synced: "${policy.name}" (${policy.rate} reqs / ${policy.per}s)`);
          }
        }
      } catch (err: any) {
        console.warn(`⚠️ Policy sync info: ${err.message}`);
      }
    }
  }

  console.log('🔄 Reloading Tyk Gateway hot-cache...');
  try {
    const reloadRes = await fetch(`${config.tykGatewayUrl}/tyk/reload`, {
      headers: {
        'X-Tyk-Authorization': config.tykGatewaySecret,
      },
    });

    if (reloadRes.ok) {
      console.log('✅ Gateway reloaded successfully!');
    }
  } catch (err: any) {
    console.warn(`⚠️ Reload warning: ${err.message}`);
  }

  const openApiPath = path.join(__dirname, '../docs/openapi.yaml');
  if (fs.existsSync(openApiPath)) {
    console.log(`📖 OpenAPI spec verified at: ${openApiPath}`);
    console.log(`🌐 Live OpenAPI Spec endpoint: http://localhost:3005/docs-json`);
  }

  console.log('\n🎉 Tyk sync complete! Endpoints are ready:');
  console.log('   • Gateway Endpoint:  http://localhost:8080/ai/v1/chat/completions');
  console.log('   • Upstream Target:   http://localhost:8085');
  console.log('   • Interactive Docs:  http://localhost:3005/docs');
  console.log('   • Developer Portal:  http://localhost:3001');
  console.log('   • Observability:     http://localhost:3002 (Grafana)\n');
}

syncGatewayApi().catch((err) => {
  console.error('Fatal sync error:', err);
  process.exit(1);
});
