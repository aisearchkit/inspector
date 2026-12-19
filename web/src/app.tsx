import React from 'react';
import { QueryProvider } from '@/shared/providers/QueryProvider';
import { Toaster } from 'sonner';

export function rootContainer(container: React.ReactNode) {
  return <QueryProvider>{container}<Toaster richColors position="top-right" theme="system" closeButton duration={4200} visibleToasts={4}/></QueryProvider>;
}
