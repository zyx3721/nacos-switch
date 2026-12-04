import { createFileRoute } from '@tanstack/react-router';
import { InstancesPage } from '@/pages/instances';

export const Route = createFileRoute('/instances')({
  component: InstancesPage,
});
