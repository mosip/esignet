import { useSyncExternalStore } from "react";

function subscribe(onChange: () => void): () => void {
  window.addEventListener("online", onChange);
  window.addEventListener("offline", onChange);
  return () => {
    window.removeEventListener("online", onChange);
    window.removeEventListener("offline", onChange);
  };
}

const getSnapshot = (): boolean =>
  typeof navigator === "undefined" || navigator.onLine !== false;

// On the server there is no network state to report; assume online.
const getServerSnapshot = (): boolean => true;

/** True while the browser reports a network connection. */
export default function useOnlineStatus(): boolean {
  return useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot);
}
