import { describe, expect, it } from 'vitest';
import { App } from 'aws-cdk-lib';
import { Match, Template } from 'aws-cdk-lib/assertions';
import { STAGES } from '../lib/config';
import { UrlShortenerStack } from '../lib/url-shortener-stack';

function synth(stage: 'dev' | 'prod', extra: Record<string, unknown> = {}) {
  const app = new App();
  const stack = new UrlShortenerStack(app, `Test-${stage}`, {
    config: STAGES[stage],
    cloudFrontPrefixListId: 'pl-test',
    ...extra,
  });
  return Template.fromStack(stack);
}

describe('UrlShortenerStack', () => {
  const dev = synth('dev');

  it('keeps PostgreSQL private, encrypted and backed up', () => {
    dev.hasResourceProperties('AWS::RDS::DBInstance', {
      PubliclyAccessible: false,
      StorageEncrypted: true,
      BackupRetentionPeriod: 7,
      Engine: 'postgres',
    });
    dev.hasResource('AWS::RDS::DBInstance', { DeletionPolicy: 'Snapshot' });
  });

  it('runs Valkey with TLS, encryption at rest and an AUTH token from Secrets Manager', () => {
    dev.hasResourceProperties('AWS::ElastiCache::ReplicationGroup', {
      Engine: 'valkey',
      TransitEncryptionEnabled: true,
      AtRestEncryptionEnabled: true,
      AuthToken: Match.objectLike({ 'Fn::Join': Match.arrayWith([Match.arrayWith(['{{resolve:secretsmanager:'])]) }),
    });
  });

  it('exposes nothing but CloudFront: internal ALB reachable only from the CloudFront prefix list', () => {
    dev.hasResourceProperties('AWS::ElasticLoadBalancingV2::LoadBalancer', { Scheme: 'internal' });
    dev.hasResourceProperties('AWS::EC2::SecurityGroupIngress', { FromPort: 80, SourcePrefixListId: 'pl-test' });
    const ingress = Object.values(dev.findResources('AWS::EC2::SecurityGroupIngress'));
    expect(ingress.some((r) => r.Properties.CidrIp === '0.0.0.0/0')).toBe(false);
    const groups = Object.values(dev.findResources('AWS::EC2::SecurityGroup'));
    for (const g of groups) {
      for (const rule of g.Properties.SecurityGroupIngress ?? []) {
        expect(rule.CidrIp).not.toBe('0.0.0.0/0');
      }
    }
    expect(ingress.map((r) => r.Properties.FromPort).sort()).toEqual([5432, 6379, 80, 8080]);
  });

  it('serves HTTPS only and forwards the viewer address to the app', () => {
    dev.hasResourceProperties('AWS::CloudFront::Distribution', {
      DistributionConfig: Match.objectLike({
        DefaultCacheBehavior: Match.objectLike({ ViewerProtocolPolicy: 'redirect-to-https' }),
      }),
    });
    dev.hasResourceProperties('AWS::CloudFront::OriginRequestPolicy', {
      OriginRequestPolicyConfig: Match.objectLike({
        HeadersConfig: {
          HeaderBehavior: 'allViewerAndWhitelistCloudFront',
          Headers: ['CloudFront-Viewer-Address', 'CloudFront-Forwarded-Proto'],
        },
      }),
    });
  });

  it('configures the API for production behind CloudFront with secrets injected at runtime', () => {
    const [taskDef] = Object.values(dev.findResources('AWS::ECS::TaskDefinition')).filter(
      (r) => r.Properties.ContainerDefinitions.length === 2,
    );
    const api = taskDef.Properties.ContainerDefinitions.find((c: { Name: string }) => c.Name === 'api');
    const env = Object.fromEntries(api.Environment.map((e: { Name: string; Value: unknown }) => [e.Name, e.Value]));
    expect(env.APP_ENV).toBe('production');
    expect(env.COOKIE_SECURE).toBe('true');
    expect(JSON.stringify(env.BASE_URL)).toContain('https://');
    expect(JSON.stringify(env.REDIS_URL)).toContain('rediss://');
    expect(api.Secrets.map((s: { Name: string }) => s.Name).sort()).toEqual(
      ['DB_HOST', 'DB_NAME', 'DB_PASSWORD', 'DB_PORT', 'DB_USER', 'JWT_SECRET', 'REDIS_PASSWORD'],
    );
    expect(JSON.stringify(api.Environment)).not.toMatch(/PASSWORD|JWT_SECRET/);
    expect(taskDef.Properties.RuntimePlatform.CpuArchitecture).toBe('ARM64');
  });

  it('hardens prod: Multi-AZ database and cache, deletion protection, retained data', () => {
    const prod = synth('prod');
    prod.hasResourceProperties('AWS::RDS::DBInstance', { MultiAZ: true, DeletionProtection: true });
    prod.hasResource('AWS::RDS::DBInstance', { DeletionPolicy: 'Retain' });
    prod.hasResourceProperties('AWS::ElastiCache::ReplicationGroup', {
      NumCacheClusters: 2,
      AutomaticFailoverEnabled: true,
    });
    prod.hasResourceProperties('AWS::ECS::Service', { DesiredCount: 2 });
  });

  it('creates a budget only when an email is given', () => {
    dev.resourceCountIs('AWS::Budgets::Budget', 0);
    synth('dev', { budgetEmail: 'billing@example.com' }).resourceCountIs('AWS::Budgets::Budget', 1);
  });

  it('requires a certificate for a custom domain', () => {
    expect(() => synth('dev', { domainName: 'sho.rt.example' })).toThrow(/certificateArn/);
  });
});
