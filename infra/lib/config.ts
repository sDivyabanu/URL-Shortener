import { Duration, RemovalPolicy } from 'aws-cdk-lib';
import * as logs from 'aws-cdk-lib/aws-logs';

export type Stage = 'dev' | 'prod';

/**
 * Per-stage sizing. Both stages run the app with production settings
 * (HTTPS only, secure cookies, private data stores); they differ in
 * redundancy, size and how carefully data is kept on teardown.
 */
export interface StageConfig {
  stage: Stage;
  /** Fargate task size (both containers share it). */
  taskCpu: number;
  taskMemoryMiB: number;
  desiredCount: number;
  /** Use FARGATE_SPOT (about 70% cheaper, can be interrupted with 2 minutes' notice). */
  useSpot: boolean;

  dbInstanceClass: string;
  dbAllocatedStorageGiB: number;
  dbMaxAllocatedStorageGiB: number;
  dbMultiAz: boolean;
  dbBackupRetention: Duration;
  dbDeletionProtection: boolean;
  /** RETAIN or SNAPSHOT: the database is never destroyed without a final copy. */
  dbRemovalPolicy: RemovalPolicy.RETAIN | RemovalPolicy.SNAPSHOT;
  dbExportLogs: boolean;

  cacheNodeType: string;
  /** 1 = single node; 2+ = primary with replicas and automatic failover. */
  cacheNodes: number;

  logRetention: logs.RetentionDays;
  albDeletionProtection: boolean;
}

export const STAGES: Record<Stage, StageConfig> = {
  dev: {
    stage: 'dev',
    taskCpu: 256,
    taskMemoryMiB: 512,
    desiredCount: 1,
    useSpot: false,
    dbInstanceClass: 't4g.micro',
    dbAllocatedStorageGiB: 20,
    dbMaxAllocatedStorageGiB: 50,
    dbMultiAz: false,
    dbBackupRetention: Duration.days(7),
    dbDeletionProtection: false,
    dbRemovalPolicy: RemovalPolicy.SNAPSHOT,
    dbExportLogs: false,
    cacheNodeType: 'cache.t4g.micro',
    cacheNodes: 1,
    logRetention: logs.RetentionDays.TWO_WEEKS,
    albDeletionProtection: false,
  },
  prod: {
    stage: 'prod',
    taskCpu: 512,
    taskMemoryMiB: 1024,
    desiredCount: 2,
    useSpot: false,
    dbInstanceClass: 't4g.small',
    dbAllocatedStorageGiB: 20,
    dbMaxAllocatedStorageGiB: 100,
    dbMultiAz: true,
    dbBackupRetention: Duration.days(14),
    dbDeletionProtection: true,
    dbRemovalPolicy: RemovalPolicy.RETAIN,
    dbExportLogs: true,
    cacheNodeType: 'cache.t4g.micro',
    cacheNodes: 2,
    logRetention: logs.RetentionDays.ONE_MONTH,
    albDeletionProtection: true,
  },
};

export function stageConfig(stage: string | undefined): StageConfig {
  if (stage !== 'dev' && stage !== 'prod') {
    throw new Error(`Unknown stage "${stage}". Use -c stage=dev or -c stage=prod.`);
  }
  return STAGES[stage];
}
