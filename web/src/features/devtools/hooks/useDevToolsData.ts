import { useQuery } from '@tanstack/react-query';
import { devtoolsService, devToolsQueryKeys } from '../services/devtools';
import type { ServerGridParams } from '@/services/api';

export function useDevToolsHistory(clusterId: number, params:ServerGridParams={}) {
  const {snapshot: _snapshot, ...keyParams}=params;
  return useQuery({
    queryKey: [...devToolsQueryKeys.history(clusterId), keyParams],
    queryFn: ({ signal }) => devtoolsService.history(clusterId, params, signal),
    placeholderData: previous => previous,
    enabled: !!clusterId,
  });
}

export function useDevToolsAudit(clusterId: number, params:ServerGridParams={}) {
  const {snapshot: _snapshot, ...keyParams}=params;
  return useQuery({
    queryKey: [...devToolsQueryKeys.audit(clusterId), keyParams],
    queryFn: ({ signal }) => devtoolsService.audit(clusterId, params, signal),
    placeholderData: previous => previous,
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
