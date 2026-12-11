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

export type ProjectPhase = "Pending" | "Active" | "Terminating";

export interface ProjectStatus {
  namespace?: string;
  phase?: ProjectPhase;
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

export type RegistryScope = "Project" | "Cluster";

export interface PullSecretRef {
  name: string;
  scope?: RegistryScope;
}

export interface SourceConfig {
  repo: string;
  image: string;
  tag?: string;
  pullSecret?: PullSecretRef;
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
  lastActor?: string;
  spec: ServiceInstanceSpec;
  status: ServiceInstanceStatus;
}

export interface Registry {
  name: string;
  server: string;
  username: string;
  /** Projects allowed to use a shared registry; empty means all. */
  projects?: string[];
  createdAt: string;
}

export interface AvailableRegistry {
  name: string;
  scope: RegistryScope;
  server: string;
}

export type LoginMethod = "admin" | "oidc";

export interface AuthProviders {
  admin: boolean;
  oidc?: { name: string; loginUrl: string };
}

export type GlobalCapability = "projects.create" | "registries.manage";

export type ProjectCapability =
  | "project.update"
  | "project.delete"
  | "environments.create"
  | "environments.delete"
  | "services.create"
  | "services.update"
  | "services.delete"
  | "registries.manage"
  | "environment.update"
  | "instances.deploy"
  | "instances.scale"
  | "instances.update"
  | "secrets.list"
  | "secrets.manage"
  | "logs.read";

export interface Me {
  user: string;
  name?: string;
  email?: string;
  method: LoginMethod;
  groups: string[];
  expiresAt: string;
  capabilities: Partial<Record<GlobalCapability, boolean>>;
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
