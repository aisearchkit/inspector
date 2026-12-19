import { useQuery } from '@tanstack/react-query';
import { api } from '@/services/api';
export function useDiagnostics(clusterId: number) {
  return useQuery({
    queryKey: ['cluster', clusterId, 'diagnostics'],
    queryFn: () => api.diagnostics(clusterId),
    enabled: !!clusterId,
    refetchOnWindowFocus: false,
  });
}
