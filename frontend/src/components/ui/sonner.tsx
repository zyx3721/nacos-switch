import { Toaster as Sonner } from 'sonner';

type ToasterProps = React.ComponentProps<typeof Sonner>;

const Toaster = ({ ...props }: ToasterProps) => {
  return (
    <Sonner
      className="toaster group"
      toastOptions={{
        classNames: {
          toast: 'ns-toast',
          title: 'ns-toast-title',
          description: 'ns-toast-description',
          closeButton: 'ns-toast-close',
        },
      }}
      {...props}
    />
  );
};

export { Toaster };
