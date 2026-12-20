import { api } from '@/services/api';
import type { DevtoolsEntry, OperationAudit } from '@/services/api';
export const devToolsQueryKeys = {
  history: (clusterId: number) => ['cluster', clusterId, 'devtools', 'history'] as const,
  audit: (clusterId: number) => ['cluster', clusterId, 'devtools', 'audit'] as const,
  mode: (clusterId: number) => ['cluster', clusterId, 'devtools', 'mode'] as const,
};

export const devtoolsService = {
  history: api.devtoolsHistory,
  audit: api.operationAudit,
  mode: api.operationMode,
  enableMode: api.enableOperationMode,
  disableMode: api.disableOperationMode,
  execute: api.devtools,
};

export type { DevtoolsEntry, OperationAudit };
