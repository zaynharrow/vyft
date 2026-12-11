export type ErrorCode =
  | "BAD_REQUEST"
  | "UNAUTHORIZED"
  | "FORBIDDEN"
  | "NOT_FOUND"
  | "CONFLICT"
  | "INTERNAL";

export interface Condition {
  type: string;
  status: "True" | "False" | "Unknown";
  reason?: string;
  message?: string;
  lastTransitionTime?: string;
}

export interface SecretKeyRef {
  name: string;
  key: string;
}

export type ServiceOutput = "host" | "port" | "internalUrl" | "url";

export interface ServiceRef {
  name: string;
  output: ServiceOutput;
}

export interface EnvVarSource {
  serviceRef?: ServiceRef;
  secretRef?: SecretKeyRef;
}

export interface EnvVar {
  name: string;
  value?: string;
  valueFrom?: EnvVarSource;
}

export interface Resources {
  cpu?: string;
  memory?: string;
}

export interface Position {
  x: number;
  y: number;
}

export interface ProjectSpec {
  displayName?: string;
  variables?: EnvVar[];
}

export interface ProjectStatus {
  environments?: string[];
  conditions?: Condition[];
  observedGeneration?: number;
}

export interface Project {
  name: string;
  createdAt: string;
  spec: ProjectSpec;
  status: ProjectStatus;
}

export type EnvironmentPhase = "Pending" | "Active" | "Terminating";

export interface EnvironmentSpec {
  project: string;
  displayName?: string;
  variables?: EnvVar[];
}

export interface EnvironmentStatus {
  namespace?: string;
  phase?: EnvironmentPhase;
  conditions?: Condition[];
  observedGeneration?: number;
}

export interface Environment {
  name: string;
  createdAt: string;
  spec: EnvironmentSpec;
  status: EnvironmentStatus;
}

export type WebhookEvent = "registry_package" | "workflow_run";

export interface TriggerConfig {
  events?: WebhookEvent[];
  secretRef: SecretKeyRef;
}

export interface Trigger {
  type: "githubWebhook";
  config: TriggerConfig;
}

export interface SourceConfig {
  repo: string;
  image: string;
  tag?: string;
  pullSecretName?: string;
}

export interface Source {
  type: "github";
  config: SourceConfig;
  trigger?: Trigger;
}

export interface HealthCheck {
  path: string;
  port?: number;
}

export interface ServiceSpec {
  project: string;
  displayName?: string;
  source: Source;
  port: number;
  healthCheck?: HealthCheck;
  replicas?: number;
  resources?: Resources;
  env?: EnvVar[];
}

export interface ServiceStatus {
  instances?: string[];
  conditions?: Condition[];
  observedGeneration?: number;
}

export interface Service {
  name: string;
  createdAt: string;
  position?: Position;
  spec: ServiceSpec;
  status: ServiceStatus;
}

export type ReleaseType = "track" | "pin";

export interface ReleaseConfig {
  tag?: string;
  digest?: string;
}

export interface Release {
  type: ReleaseType;
  config?: ReleaseConfig;
}

export type ServiceInstancePhase =
  | "Pending"
  | "Deploying"
  | "Running"
  | "Failed";

export interface Outputs {
  host?: string;
  port?: number;
  internalUrl?: string;
  url?: string;
}

export interface ServiceInstanceSpec {
  service: string;
  release: Release;
  replicas?: number;
  resources?: Resources;
  env?: EnvVar[];
  domains?: string[];
}

export interface ServiceInstanceStatus {
  digest?: string;
  image?: string;
  phase?: ServiceInstancePhase;
  url?: string;
  readyReplicas?: number;
  lastDeployedAt?: string;
  lastResolvedRequest?: string;
  outputs?: Outputs;
  conditions?: Condition[];
  observedGeneration?: number;
}

export interface ServiceInstance {
  name: string;
  namespace: string;
  createdAt: string;
  spec: ServiceInstanceSpec;
  status: ServiceInstanceStatus;
}

export interface Registry {
  name: string;
  server: string;
  username: string;
  createdAt: string;
}

export interface EnvSecret {
  name: string;
  keys: string[];
  createdAt: string;
}

export interface LogLine {
  timestamp: string;
  level: string;
  message: string;
  pod: string;
  container: string;
}

export interface ServiceEvent {
  id: string;
  type: string;
  reason: string;
  message: string;
  timestamp: string;
  involvedKind: string;
  involvedName: string;
  count: number;
}
