import { Stack, Validations } from 'aws-cdk-lib';

/**
 * cdk-nag (AwsSolutions) findings that are accepted on purpose, each with the
 * reason. Every other finding is reported at synth.
 */
export function applyNagSuppressions(stack: Stack): void {
  for (const ack of [
    {
      id: 'AwsSolutions-VPC7',
      reason: 'VPC Flow Logs add CloudWatch cost; enable for prod audits if required.',
    },
    {
      id: 'AwsSolutions-ELB2',
      reason: 'ALB access logs need an S3 bucket and add cost; CloudFront and app logs cover request tracing.',
    },
    {
      id: 'AwsSolutions-CFR1',
      reason: 'No geo restriction: a public URL shortener serves all countries.',
    },
    {
      id: 'AwsSolutions-CFR2',
      reason: 'AWS WAF (~$5+/month) is optional; the app enforces per-IP rate limits. Recommended for prod.',
    },
    {
      id: 'AwsSolutions-CFR3',
      reason: 'CloudFront standard logs disabled to avoid S3/log costs in a portfolio deployment.',
    },
    {
      id: 'AwsSolutions-CFR4',
      reason: 'Without a custom domain the default *.cloudfront.net certificate is used; its TLS policy is set by CloudFront.',
    },
    {
      id: 'AwsSolutions-CFR5',
      reason: 'Origin is a private VPC origin (internal ALB) reached over the AWS network; TLS terminates at CloudFront.',
    },
    {
      id: 'AwsSolutions-RDS3',
      reason: 'Multi-AZ is enabled for the prod stage; dev is single-AZ to halve database cost.',
    },
    {
      id: 'AwsSolutions-RDS10',
      reason: 'Deletion protection is enabled for prod; dev keeps a final snapshot on delete instead.',
    },
    {
      id: 'AwsSolutions-RDS11',
      reason: 'Default port 5432 is reachable only from the app security group in isolated subnets.',
    },
    {
      id: 'AwsSolutions-SMG4',
      reason: 'Secret rotation would require a rotation Lambda (and NAT or endpoints); rotate manually or enable later.',
    },
    {
      id: 'AwsSolutions-AEC5',
      reason: 'Default port 6379 is reachable only from the app security group in isolated subnets.',
    },
    {
      id: 'AwsSolutions-ECS2',
      reason: 'Only non-secret settings are plain environment variables; all credentials are injected from Secrets Manager.',
    },
    {
      id: 'AwsSolutions-IAM5',
      reason: 'CDK-generated grants for ECR pull / log streams use resource-scoped wildcards required by those APIs.',
    },
    {
      id: 'AwsSolutions-EC23',
      reason: 'ALB ingress is restricted to the CloudFront origin-facing managed prefix list.',
    },
    {
      id: 'AwsSolutions-ECS4',
      reason: 'Container Insights is billed per metric; standard ECS metrics and CloudWatch Logs are enough here.',
    },
    {
      id: 'AwsSolutions-AEC4',
      reason: 'The cache is Multi-AZ in prod; dev uses one node because Valkey is only a cache (PostgreSQL fallback).',
    },
    {
      id: 'AwsSolutions-IAM4',
      reason: 'AWSLambdaBasicExecutionRole is used only by the CDK log-retention helper (prod RDS log export).',
    },
  ]) {
    Validations.of(stack).acknowledge(ack);
  }
}
