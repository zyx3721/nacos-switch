import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { OperationProgressDialog } from '@/components/dialogs/operation-progress-dialog';

type OperationProgressContextValue = {
  operationId: number | null;
  openOperation: (operationId: number) => void;
  closeOperation: () => void;
};

const OperationProgressContext = createContext<OperationProgressContextValue | null>(null);

export function OperationProgressProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const [operationId, setOperationId] = useState<number | null>(null);

  const invalidateOperationData = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: ['instances'] });
    void queryClient.invalidateQueries({ queryKey: ['operations'] });
    void queryClient.invalidateQueries({ queryKey: ['active-operations'] });
    void queryClient.invalidateQueries({ queryKey: ['dashboard'] });
    void queryClient.invalidateQueries({ queryKey: ['audit-logs'] });
  }, [queryClient]);

  const openOperation = useCallback((nextOperationId: number) => {
    setOperationId(nextOperationId);
  }, []);

  const closeOperation = useCallback(() => {
    setOperationId(null);
    invalidateOperationData();
  }, [invalidateOperationData]);

  const value = useMemo(
    () => ({ operationId, openOperation, closeOperation }),
    [closeOperation, openOperation, operationId]
  );

  return (
    <OperationProgressContext.Provider value={value}>
      {children}
      <OperationProgressDialog
        operationId={operationId}
        onRetry={openOperation}
        onVerified={invalidateOperationData}
        onClose={closeOperation}
      />
    </OperationProgressContext.Provider>
  );
}

export function useOperationProgress(): OperationProgressContextValue {
  const context = useContext(OperationProgressContext);
  if (!context) {
    throw new Error('useOperationProgress 必须在 OperationProgressProvider 内使用');
  }
  return context;
}
