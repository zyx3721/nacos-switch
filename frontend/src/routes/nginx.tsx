import { createFileRoute } from '@tanstack/react-router';
import { NginxPage } from '@/pages/nginx';

export const Route = createFileRoute('/nginx')({
  component: NginxPage,
});
