import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { AlertTriangle, CheckCircle2, Info, X, XCircle } from "lucide-react";

/**
 * Transient action feedback. Pages report the outcome of a write next to the
 * control that caused it; this host covers the cases where the control is
 * gone by the time the request settles (a dialog that closed, a row that was
 * removed) so the result is never silent.
 */

export type ToastKind = "success" | "danger" | "warning" | "info";

type Toast = {
  id: number;
  kind: ToastKind;
  title: string;
  detail?: string;
};

type ToastInput = {
  kind?: ToastKind;
  title: string;
  detail?: string;
  /** Milliseconds before auto-dismiss. Errors stay until dismissed. */
  duration?: number;
};

type ToastAPI = {
  notify: (input: ToastInput) => number;
  dismiss: (id: number) => void;
};

const ToastContext = createContext<ToastAPI | null>(null);

const icons = {
  success: CheckCircle2,
  danger: XCircle,
  warning: AlertTriangle,
  info: Info,
} as const;

const DEFAULT_DURATION = 5000;

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([]);
  const nextID = useRef(1);
  const timers = useRef(new Map<number, ReturnType<typeof setTimeout>>());

  const dismiss = useCallback((id: number) => {
    const timer = timers.current.get(id);
    if (timer !== undefined) {
      clearTimeout(timer);
      timers.current.delete(id);
    }
    setToasts((current) => current.filter((toast) => toast.id !== id));
  }, []);

  const notify = useCallback(
    ({ kind = "success", title, detail, duration }: ToastInput) => {
      const id = nextID.current++;
      setToasts((current) => [...current, { id, kind, title, detail }]);
      // Errors and warnings are the ones a user must actually read, so they
      // stay until dismissed instead of disappearing on a timer.
      const timeout =
        duration ??
        (kind === "danger" || kind === "warning" ? 0 : DEFAULT_DURATION);
      if (timeout > 0)
        timers.current.set(
          id,
          setTimeout(() => dismiss(id), timeout),
        );
      return id;
    },
    [dismiss],
  );

  useEffect(() => {
    const pending = timers.current;
    return () => {
      for (const timer of pending.values()) clearTimeout(timer);
      pending.clear();
    };
  }, []);

  const api = useMemo(() => ({ notify, dismiss }), [notify, dismiss]);

  return (
    <ToastContext.Provider value={api}>
      {children}
      <div className="rs-toasts" role="region" aria-label="Notifications">
        {toasts.map((toast) => {
          const Icon = icons[toast.kind];
          return (
            <div
              key={toast.id}
              className={`rs-toast is-${toast.kind}`}
              role={toast.kind === "danger" ? "alert" : "status"}
            >
              <Icon size={18} aria-hidden="true" className="rs-toast-icon" />
              <div className="rs-toast-copy">
                <span className="rs-toast-title">{toast.title}</span>
                {toast.detail && (
                  <span className="rs-toast-detail">{toast.detail}</span>
                )}
              </div>
              <button
                type="button"
                className="rs-toast-close"
                aria-label="Dismiss notification"
                onClick={() => dismiss(toast.id)}
              >
                <X size={15} aria-hidden="true" />
              </button>
            </div>
          );
        })}
      </div>
    </ToastContext.Provider>
  );
}

/**
 * Returns the toast API. Outside a provider it degrades to a no-op so a
 * component can be rendered in isolation (tests, storybook-style previews)
 * without every caller having to guard the call.
 */
export function useToast(): ToastAPI {
  const api = useContext(ToastContext);
  return api ?? NOOP;
}

const NOOP: ToastAPI = {
  notify: () => 0,
  dismiss: () => {},
};
