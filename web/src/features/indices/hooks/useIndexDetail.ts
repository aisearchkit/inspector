import { useQuery } from '@tanstack/react-query';
import { api } from '@/services/api';
export function useIndexDetail(clusterId: number, name: string) {
  return useQuery({ queryKey: ['cluster', clusterId, 'index-detail', name], queryFn: () => api.indexDetail(clusterId, name), enabled: !!clusterId && !!name });
}
