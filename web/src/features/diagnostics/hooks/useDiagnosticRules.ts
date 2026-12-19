import { useQuery } from '@tanstack/react-query';
import { api } from '@/services/api';
export function useDiagnosticRules(clusterId: number) {
  return useQuery({ queryKey: ['cluster', clusterId, 'diagnostic-rules'], queryFn: () => api.diagnosticRules(clusterId), enabled: !!clusterId });
}

export function useDiagnosticRuleCatalog(clusterId: number) {
  return useQuery({ queryKey: ['cluster', clusterId, 'diagnostic-rule-catalog'], queryFn: () => api.diagnosticRuleCatalog(clusterId), enabled: !!clusterId, staleTime: 5 * 60 * 1000 });
}
