import type { components } from '../../../api/generated/schema.d.ts'

type Schemas = components['schemas']

export type ClusterRuntime = Schemas['ClusterRuntime']
export type ClusterNodeStatus = Schemas['ClusterNodeStatus']
export type ClusterCheckStatus = Schemas['ClusterCheckStatus']
export type ClusterWebSocketCounts = Schemas['ClusterWebSocketCounts']
export type ClusterNode = Schemas['ClusterNode']
export type ClusterHACheck = Schemas['ClusterHACheck']
export type ClusterHACheckKey = ClusterHACheck['key']
export type ClusterStatusResponse = Schemas['ClusterStatusResponse']
