import { App, Validations } from 'aws-cdk-lib';
import { AwsSolutionsChecks } from 'cdk-nag';
import { stageConfig } from '../lib/config';
import { UrlShortenerStack } from '../lib/url-shortener-stack';
import { applyNagSuppressions } from '../lib/nag-suppressions';

const app = new App();
const ctx = (key: string): string | undefined => {
  const v = app.node.tryGetContext(key);
  return v === undefined || v === '' ? undefined : String(v);
};

const config = stageConfig(ctx('stage'));
const region = ctx('region') ?? process.env.CDK_DEFAULT_REGION ?? 'ap-south-1';

const stack = new UrlShortenerStack(app, `UrlShortener-${config.stage}`, {
  config,
  // The account comes from the active AWS CLI login; the region is pinned.
  env: { account: process.env.CDK_DEFAULT_ACCOUNT, region },
  description: `URL shortener (${config.stage}): CloudFront, ECS Fargate, RDS PostgreSQL, ElastiCache Valkey`,
  domainName: ctx('domainName'),
  certificateArn: ctx('certificateArn'),
  cloudFrontPrefixListId: ctx('cloudFrontPrefixListId'),
  budgetEmail: ctx('budgetEmail'),
  budgetLimitUsd: ctx('budgetLimitUsd') ? Number(ctx('budgetLimitUsd')) : undefined,
  terminationProtection: config.stage === 'prod',
});

applyNagSuppressions(stack);
Validations.of(app).addPlugins(new AwsSolutionsChecks(app, { verbose: true }));
