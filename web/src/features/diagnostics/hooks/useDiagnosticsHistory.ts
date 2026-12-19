import { useQuery } from '@tanstack/react-query';
import { api } from '@/services/api';
export function useDiagnosticsHistory(clusterId: number) {
  return useQuery({ queryKey: ['cluster', clusterId, 'diagnostics-history'], queryFn: () => api.diagnosticHistory(clusterId), enabled: !!clusterId });
}
