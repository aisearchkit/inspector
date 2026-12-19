import { api } from '@/services/api';
export const devtoolsService = {
  history: api.devtoolsHistory,
  audit: api.operationAudit,
  mode: api.operationMode,
  enableMode: api.enableOperationMode,
  disableMode: api.disableOperationMode,
  execute: api.devtools,
};
