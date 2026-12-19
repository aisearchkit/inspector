import { toast as sonnerToast } from 'sonner';

/** Central notification API. Features depend on Inspect's semantics, not a vendor import. */
export const toast = {
  success: sonnerToast.success,
  error: sonnerToast.error,
  warning: sonnerToast.warning,
  info: sonnerToast.info,
  message: sonnerToast.message,
  loading: sonnerToast.loading,
  promise: sonnerToast.promise,
  dismiss: sonnerToast.dismiss,
};
