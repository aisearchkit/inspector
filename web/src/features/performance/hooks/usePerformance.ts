import { useQuery } from '@tanstack/react-query';
import { api } from '@/services/api';
export function usePerformance(clusterId: number, range: string) {
  return useQuery({ queryKey: ['cluster', clusterId, 'performance', range], queryFn: ({signal}) => api.performance(clusterId, range, signal), enabled: !!clusterId, refetchInterval: 15_000 });
}
