import * as path from 'node:path';
import { CfnOutput, Duration, RemovalPolicy, Stack, StackProps, Tags } from 'aws-cdk-lib';
import { Construct } from 'constructs';
import * as acm from 'aws-cdk-lib/aws-certificatemanager';
import * as budgets from 'aws-cdk-lib/aws-budgets';
import * as cloudfront from 'aws-cdk-lib/aws-cloudfront';
import * as origins from 'aws-cdk-lib/aws-cloudfront-origins';
import * as ec2 from 'aws-cdk-lib/aws-ec2';
import { Platform } from 'aws-cdk-lib/aws-ecr-assets';
import * as ecs from 'aws-cdk-lib/aws-ecs';
import * as elasticache from 'aws-cdk-lib/aws-elasticache';
import * as elbv2 from 'aws-cdk-lib/aws-elasticloadbalancingv2';
import * as logs from 'aws-cdk-lib/aws-logs';
import * as rds from 'aws-cdk-lib/aws-rds';
import * as secretsmanager from 'aws-cdk-lib/aws-secretsmanager';
import { StageConfig } from './config';

export interface UrlShortenerStackProps extends StackProps {
  config: StageConfig;
  /** Optional custom domain, e.g. "sho.rt". Requires certificateArn. */
  domainName?: string;
  /** ACM certificate in us-east-1 covering domainName (CloudFront requirement). */
  certificateArn?: string;
  /** Overrides the lookup of com.amazonaws.global.cloudfront.origin-facing (tests / offline synth). */
  cloudFrontPrefixListId?: string;
  /** When set, creates a monthly cost budget that emails this address. */
  budgetEmail?: string;
  budgetLimitUsd?: number;
}

const API_PORT = 8081; // Go API, reachable only inside the task (localhost)
const WEB_PORT = 8080; // nginx: serves the SPA and proxies to the API

/**
 * One public entry point (CloudFront, HTTPS) in front of a private stack:
 *
 *   Browser ─HTTPS─► CloudFront ─VPC origin─► internal ALB ─► Fargate task
 *                                                              ├─ web (nginx: SPA + reverse proxy)
 *                                                              └─ api (Go: REST, redirects, click workers)
 *                                                                   ├─► RDS PostgreSQL (isolated subnets)
 *                                                                   └─► ElastiCache Valkey (isolated subnets, TLS + AUTH)
 */
export class UrlShortenerStack extends Stack {
  constructor(scope: Construct, id: string, props: UrlShortenerStackProps) {
    super(scope, id, props);
    const cfg = props.config;
    Tags.of(this).add('app', 'url-shortener');
    Tags.of(this).add('stage', cfg.stage);

    // ---------------------------------------------------------------- Network
    // No NAT gateway (~$33/month): tasks get a public IP for outbound calls
    // (ECR, Secrets Manager, CloudWatch) but accept inbound traffic only from
    // the ALB. Databases live in isolated subnets with no route to the internet.
    const vpc = new ec2.Vpc(this, 'Vpc', {
      maxAzs: 2,
      natGateways: 0,
      subnetConfiguration: [
        { name: 'public', subnetType: ec2.SubnetType.PUBLIC, cidrMask: 24 },
        { name: 'isolated', subnetType: ec2.SubnetType.PRIVATE_ISOLATED, cidrMask: 24 },
      ],
    });

    const albSg = new ec2.SecurityGroup(this, 'AlbSg', {
      vpc,
      description: 'Internal ALB: HTTP from CloudFront VPC origin only',
      allowAllOutbound: false,
    });
    const serviceSg = new ec2.SecurityGroup(this, 'ServiceSg', {
      vpc,
      description: 'Fargate tasks: nginx port from the ALB only',
      allowAllOutbound: true,
    });
    const dbSg = new ec2.SecurityGroup(this, 'DbSg', {
      vpc,
      description: 'PostgreSQL: from app tasks only',
      allowAllOutbound: false,
    });
    const cacheSg = new ec2.SecurityGroup(this, 'CacheSg', {
      vpc,
      description: 'Valkey: from app tasks only',
      allowAllOutbound: false,
    });
    dbSg.addIngressRule(serviceSg, ec2.Port.tcp(5432), 'PostgreSQL from app tasks');
    cacheSg.addIngressRule(serviceSg, ec2.Port.tcp(6379), 'Valkey from app tasks');

    const cfOriginFacing = props.cloudFrontPrefixListId
      ? ec2.PrefixList.fromPrefixListId(this, 'CloudFrontOriginFacing', props.cloudFrontPrefixListId)
      : ec2.PrefixList.fromLookup(this, 'CloudFrontOriginFacing', {
          prefixListName: 'com.amazonaws.global.cloudfront.origin-facing',
        });
    albSg.addIngressRule(ec2.Peer.prefixList(cfOriginFacing.prefixListId), ec2.Port.tcp(80), 'CloudFront origin-facing');

    // ---------------------------------------------------------------- Secrets
    const jwtSecret = new secretsmanager.Secret(this, 'JwtSecret', {
      description: 'URL shortener: JWT signing key',
      generateSecretString: { passwordLength: 64, excludePunctuation: true },
    });
    const cacheAuth = new secretsmanager.Secret(this, 'CacheAuthToken', {
      description: 'URL shortener: Valkey AUTH token',
      // AUTH tokens: 16-128 printable characters, no punctuation keeps it URL- and shell-safe.
      generateSecretString: { passwordLength: 64, excludePunctuation: true },
    });

    // --------------------------------------------------------------- Database
    const db = new rds.DatabaseInstance(this, 'Postgres', {
      engine: rds.DatabaseInstanceEngine.postgres({ version: rds.PostgresEngineVersion.VER_17 }),
      instanceType: new ec2.InstanceType(cfg.dbInstanceClass),
      vpc,
      vpcSubnets: { subnetType: ec2.SubnetType.PRIVATE_ISOLATED },
      securityGroups: [dbSg],
      publiclyAccessible: false,
      databaseName: 'urlshortener',
      credentials: rds.Credentials.fromGeneratedSecret('urlshortener', {
        secretName: `url-shortener/${cfg.stage}/db`,
      }),
      allocatedStorage: cfg.dbAllocatedStorageGiB,
      maxAllocatedStorage: cfg.dbMaxAllocatedStorageGiB,
      storageType: rds.StorageType.GP3,
      storageEncrypted: true,
      multiAz: cfg.dbMultiAz,
      backupRetention: cfg.dbBackupRetention,
      copyTagsToSnapshot: true,
      deleteAutomatedBackups: false,
      deletionProtection: cfg.dbDeletionProtection,
      removalPolicy: cfg.dbRemovalPolicy,
      autoMinorVersionUpgrade: true,
      cloudwatchLogsExports: cfg.dbExportLogs ? ['postgresql'] : undefined,
      cloudwatchLogsRetention: cfg.dbExportLogs ? cfg.logRetention : undefined,
      // PostgreSQL 15+ on RDS enforces TLS (rds.force_ssl=1) by default.
    });
    const dbSecret = db.secret!;

    // ------------------------------------------------------------------ Cache
    const cacheSubnets = new elasticache.CfnSubnetGroup(this, 'CacheSubnets', {
      description: 'URL shortener cache subnets',
      subnetIds: vpc.isolatedSubnets.map((s) => s.subnetId),
    });
    const cache = new elasticache.CfnReplicationGroup(this, 'Valkey', {
      replicationGroupDescription: `URL shortener redirect cache (${cfg.stage})`,
      engine: 'valkey',
      engineVersion: '8.0',
      cacheNodeType: cfg.cacheNodeType,
      numCacheClusters: cfg.cacheNodes,
      automaticFailoverEnabled: cfg.cacheNodes > 1,
      multiAzEnabled: cfg.cacheNodes > 1,
      port: 6379,
      transitEncryptionEnabled: true,
      atRestEncryptionEnabled: true,
      authToken: cacheAuth.secretValue.unsafeUnwrap(), // CloudFormation dynamic reference, not a literal
      cacheSubnetGroupName: cacheSubnets.ref,
      securityGroupIds: [cacheSg.securityGroupId],
      snapshotRetentionLimit: 0, // pure cache: PostgreSQL is the source of truth
      autoMinorVersionUpgrade: true,
    });

    // ------------------------------------------------------------ Load balancer
    const alb = new elbv2.ApplicationLoadBalancer(this, 'Alb', {
      vpc,
      internetFacing: false,
      vpcSubnets: { subnetType: ec2.SubnetType.PRIVATE_ISOLATED },
      securityGroup: albSg,
      deletionProtection: cfg.albDeletionProtection,
      dropInvalidHeaderFields: true,
    });
    const listener = alb.addListener('Http', { port: 80, open: false });

    // ------------------------------------------------------------- CloudFront
    const certificate = props.certificateArn
      ? acm.Certificate.fromCertificateArn(this, 'Certificate', props.certificateArn)
      : undefined;
    if (props.domainName && !certificate) {
      throw new Error('domainName requires certificateArn (an ACM certificate in us-east-1).');
    }

    const appOrigin = origins.VpcOrigin.withApplicationLoadBalancer(alb, {
      httpPort: 80,
      protocolPolicy: cloudfront.OriginProtocolPolicy.HTTP_ONLY,
    });
    const appRequests = new cloudfront.OriginRequestPolicy(this, 'AppOriginRequests', {
      comment: 'URL shortener: forward everything plus the real viewer address',
      headerBehavior: cloudfront.OriginRequestHeaderBehavior.all(
        'CloudFront-Viewer-Address',
        'CloudFront-Forwarded-Proto',
      ),
      cookieBehavior: cloudfront.OriginRequestCookieBehavior.all(),
      queryStringBehavior: cloudfront.OriginRequestQueryStringBehavior.all(),
    });

    const distribution = new cloudfront.Distribution(this, 'Cdn', {
      comment: `URL shortener (${cfg.stage})`,
      domainNames: props.domainName ? [props.domainName] : undefined,
      certificate,
      // Only applies with a custom certificate; the *.cloudfront.net certificate's policy is fixed by AWS.
      minimumProtocolVersion: certificate ? cloudfront.SecurityPolicyProtocol.TLS_V1_2_2021 : undefined,
      httpVersion: cloudfront.HttpVersion.HTTP2_AND_3,
      priceClass: cloudfront.PriceClass.PRICE_CLASS_200,
      // Dynamic by default: API calls, redirects (must reach the API to be counted)
      // and HTML are never cached.
      defaultBehavior: {
        origin: appOrigin,
        viewerProtocolPolicy: cloudfront.ViewerProtocolPolicy.REDIRECT_TO_HTTPS,
        allowedMethods: cloudfront.AllowedMethods.ALLOW_ALL,
        cachePolicy: cloudfront.CachePolicy.CACHING_DISABLED,
        originRequestPolicy: appRequests,
        compress: true,
      },
      additionalBehaviors: {
        // Fingerprinted Vite build output: cache at the edge.
        '/assets/*': {
          origin: appOrigin,
          viewerProtocolPolicy: cloudfront.ViewerProtocolPolicy.REDIRECT_TO_HTTPS,
          allowedMethods: cloudfront.AllowedMethods.ALLOW_GET_HEAD,
          cachePolicy: cloudfront.CachePolicy.CACHING_OPTIMIZED,
          compress: true,
        },
      },
    });
    const publicUrl = `https://${props.domainName ?? distribution.distributionDomainName}`;

    // ---------------------------------------------------------------- Compute
    const cluster = new ecs.Cluster(this, 'Cluster', {
      vpc,
      containerInsightsV2: ecs.ContainerInsights.DISABLED, // enable for deeper metrics (extra cost)
      enableFargateCapacityProviders: true,
    });

    const logGroup = new logs.LogGroup(this, 'AppLogs', {
      retention: cfg.logRetention,
      removalPolicy: cfg.stage === 'prod' ? RemovalPolicy.RETAIN : RemovalPolicy.DESTROY,
    });

    const apiImage = ecs.ContainerImage.fromAsset(path.join(__dirname, '../../backend'), {
      platform: Platform.LINUX_ARM64,
    });
    const webImage = ecs.ContainerImage.fromAsset(path.join(__dirname, '../../frontend'), {
      platform: Platform.LINUX_ARM64,
    });

    // Credentials come from Secrets Manager at task start; nothing secret is in
    // the task definition, image or template.
    const apiSecrets: Record<string, ecs.Secret> = {
      DB_HOST: ecs.Secret.fromSecretsManager(dbSecret, 'host'),
      DB_PORT: ecs.Secret.fromSecretsManager(dbSecret, 'port'),
      DB_USER: ecs.Secret.fromSecretsManager(dbSecret, 'username'),
      DB_PASSWORD: ecs.Secret.fromSecretsManager(dbSecret, 'password'),
      DB_NAME: ecs.Secret.fromSecretsManager(dbSecret, 'dbname'),
      JWT_SECRET: ecs.Secret.fromSecretsManager(jwtSecret),
      REDIS_PASSWORD: ecs.Secret.fromSecretsManager(cacheAuth),
    };
    const apiEnvironment: Record<string, string> = {
      APP_ENV: 'production',
      LOG_LEVEL: 'info',
      HTTP_ADDR: `:${API_PORT}`,
      BASE_URL: publicUrl,
      FRONTEND_URL: publicUrl,
      CORS_ALLOWED_ORIGINS: publicUrl,
      COOKIE_SECURE: 'true',
      // nginx (same task) is the only client; it forwards CloudFront's viewer address.
      TRUST_PROXY: 'true',
      DB_SSLMODE: 'require',
      DB_MAX_CONNS: '10',
      AUTO_MIGRATE: 'true', // advisory-locked, safe with several tasks starting at once
      REDIS_URL: `rediss://${cache.attrPrimaryEndPointAddress}:${cache.attrPrimaryEndPointPort}/0`,
    };

    const taskDef = new ecs.FargateTaskDefinition(this, 'AppTask', {
      cpu: cfg.taskCpu,
      memoryLimitMiB: cfg.taskMemoryMiB,
      runtimePlatform: {
        cpuArchitecture: ecs.CpuArchitecture.ARM64,
        operatingSystemFamily: ecs.OperatingSystemFamily.LINUX,
      },
    });
    const api = taskDef.addContainer('api', {
      image: apiImage,
      essential: true,
      environment: apiEnvironment,
      secrets: apiSecrets,
      readonlyRootFilesystem: true,
      logging: ecs.LogDrivers.awsLogs({ logGroup, streamPrefix: 'api' }),
      healthCheck: {
        command: ['CMD-SHELL', `wget -qO- http://127.0.0.1:${API_PORT}/health >/dev/null || exit 1`],
        interval: Duration.seconds(15),
        timeout: Duration.seconds(5),
        retries: 3,
        startPeriod: Duration.seconds(30),
      },
      stopTimeout: Duration.seconds(30), // graceful shutdown drains the click queue
    });
    const web = taskDef.addContainer('web', {
      image: webImage,
      essential: true,
      environment: {
        API_UPSTREAM: `127.0.0.1:${API_PORT}`,
        TRUST_CLOUDFRONT_VIEWER_ADDRESS: 'on',
      },
      portMappings: [{ containerPort: WEB_PORT, name: 'web' }],
      logging: ecs.LogDrivers.awsLogs({ logGroup, streamPrefix: 'web' }),
      healthCheck: {
        command: ['CMD-SHELL', `wget -qO- http://127.0.0.1:${WEB_PORT}/ >/dev/null || exit 1`],
        interval: Duration.seconds(15),
        timeout: Duration.seconds(5),
        retries: 3,
        startPeriod: Duration.seconds(10),
      },
    });
    web.addContainerDependencies({ container: api, condition: ecs.ContainerDependencyCondition.HEALTHY });

    const service = new ecs.FargateService(this, 'AppService', {
      cluster,
      taskDefinition: taskDef,
      desiredCount: cfg.desiredCount,
      assignPublicIp: true,
      vpcSubnets: { subnetType: ec2.SubnetType.PUBLIC },
      securityGroups: [serviceSg],
      minHealthyPercent: 100,
      maxHealthyPercent: 200,
      circuitBreaker: { enable: true, rollback: true },
      healthCheckGracePeriod: Duration.seconds(90),
      capacityProviderStrategies: [
        { capacityProvider: cfg.useSpot ? 'FARGATE_SPOT' : 'FARGATE', weight: 1 },
      ],
    });

    listener.addTargets('App', {
      port: WEB_PORT,
      protocol: elbv2.ApplicationProtocol.HTTP,
      targets: [service.loadBalancerTarget({ containerName: 'web', containerPort: WEB_PORT })],
      deregistrationDelay: Duration.seconds(20),
      healthCheck: {
        path: '/health', // proxied by nginx to the API: checks both containers
        healthyHttpCodes: '200',
        interval: Duration.seconds(15),
        timeout: Duration.seconds(5),
        healthyThresholdCount: 2,
        unhealthyThresholdCount: 3,
      },
    });

    // One-off migration task (`migrate up | down N | status`), run on demand
    // with `aws ecs run-task`. The API also migrates on start (AUTO_MIGRATE).
    const migrateTask = new ecs.FargateTaskDefinition(this, 'MigrateTask', {
      cpu: 256,
      memoryLimitMiB: 512,
      runtimePlatform: {
        cpuArchitecture: ecs.CpuArchitecture.ARM64,
        operatingSystemFamily: ecs.OperatingSystemFamily.LINUX,
      },
    });
    migrateTask.addContainer('migrate', {
      image: apiImage,
      entryPoint: ['/usr/local/bin/migrate'],
      command: ['status'],
      environment: { DB_SSLMODE: 'require' },
      secrets: {
        DB_HOST: apiSecrets.DB_HOST,
        DB_PORT: apiSecrets.DB_PORT,
        DB_USER: apiSecrets.DB_USER,
        DB_PASSWORD: apiSecrets.DB_PASSWORD,
        DB_NAME: apiSecrets.DB_NAME,
      },
      readonlyRootFilesystem: true,
      logging: ecs.LogDrivers.awsLogs({ logGroup, streamPrefix: 'migrate' }),
    });

    // ----------------------------------------------------------------- Budget
    if (props.budgetEmail) {
      new budgets.CfnBudget(this, 'MonthlyBudget', {
        budget: {
          budgetName: `url-shortener-${cfg.stage}-monthly`,
          budgetType: 'COST',
          timeUnit: 'MONTHLY',
          budgetLimit: { amount: props.budgetLimitUsd ?? 70, unit: 'USD' },
        },
        notificationsWithSubscribers: [50, 80, 100].map((threshold) => ({
          notification: {
            notificationType: threshold === 100 ? 'FORECASTED' : 'ACTUAL',
            comparisonOperator: 'GREATER_THAN',
            threshold,
            thresholdType: 'PERCENTAGE',
          },
          subscribers: [{ subscriptionType: 'EMAIL', address: props.budgetEmail! }],
        })),
      });
    }

    // ---------------------------------------------------------------- Outputs
    new CfnOutput(this, 'AppUrl', { value: publicUrl, description: 'Public URL (short links use this origin)' });
    new CfnOutput(this, 'CloudFrontDomain', { value: distribution.distributionDomainName });
    new CfnOutput(this, 'DistributionId', { value: distribution.distributionId });
    new CfnOutput(this, 'ClusterName', { value: cluster.clusterName });
    new CfnOutput(this, 'ServiceName', { value: service.serviceName });
    new CfnOutput(this, 'MigrateTaskDefinition', { value: migrateTask.family });
    new CfnOutput(this, 'TaskSubnets', { value: vpc.publicSubnets.map((s) => s.subnetId).join(',') });
    new CfnOutput(this, 'TaskSecurityGroup', { value: serviceSg.securityGroupId });
    new CfnOutput(this, 'LogGroupName', { value: logGroup.logGroupName });
    new CfnOutput(this, 'DatabaseSecretName', { value: dbSecret.secretName });
    new CfnOutput(this, 'DatabaseEndpoint', { value: db.dbInstanceEndpointAddress });
    new CfnOutput(this, 'CacheEndpoint', { value: cache.attrPrimaryEndPointAddress });
  }
}
