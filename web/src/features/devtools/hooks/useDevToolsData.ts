import { useQuery } from '@tanstack/react-query';
import { devtoolsService, devToolsQueryKeys } from '../services/devtools';

export function useDevToolsHistory(clusterId: number) {
  return useQuery({
    queryKey: devToolsQueryKeys.history(clusterId),
    queryFn: ({ signal }) => devtoolsService.history(clusterId, signal),
    enabled: !!clusterId,
  });
}

export function useDevToolsAudit(clusterId: number) {
  return useQuery({
    queryKey: devToolsQueryKeys.audit(clusterId),
    queryFn: ({ signal }) => devtoolsService.audit(clusterId, signal),
    enabled: !!clusterId,
  });
}

export function useDevToolsMode(clusterId: number) {
  return useQuery({
    queryKey: devToolsQueryKeys.mode(clusterId),
    queryFn: ({ signal }) => devtoolsService.mode(clusterId, signal),
    enabled: !!clusterId,
    staleTime: 0,
    refetchOnMount: 'always',
  });
}
