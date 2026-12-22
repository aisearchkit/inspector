import { useQuery } from '@tanstack/react-query';
import { api, type ServerGridParams } from '@/services/api';
export function useInspectionHistory(clusterId: number, params:ServerGridParams={}) {
  const {snapshot: _snapshot, ...keyParams}=params;
  return useQuery({ queryKey: ['cluster', clusterId, 'inspection-history', keyParams], queryFn: ({signal}) => api.history(clusterId, signal, params), placeholderData: previous => previous, enabled: !!clusterId });
}
