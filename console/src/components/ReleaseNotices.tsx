import { useEffect, useState } from "react";
import { Alert } from "antd";
import { useLingui } from "@lingui/react/macro";
import { api } from "../services/api/client";

type Notice = {
  version: string;
  summary: string;
  before?: string;
  security: boolean;
};
export function ReleaseNotices({ user }: { user: string }) {
  const { t } = useLingui();
  const [notices, setNotices] = useState<Notice[]>([]);
  const key = (version: string) => "release.hidden." + user + "." + version;
  useEffect(() => {
    let active = true;
    const load = async () => {
      try {
        const rows = await api.get<Notice[]>("/api/releases.available");
        if (active && Array.isArray(rows))
          setNotices(
            rows.filter((item) => {
              if (item.security) return true;
              try {
                return !localStorage.getItem(key(item.version));
              } catch {
                return true;
              }
            }),
          );
      } catch {
        /* Availability of the release file must not block workspace access. */
      }
    };
    void load();
    const timer = window.setInterval(load, 3600000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [user]);
  return (
    <>
      {notices.map((item) => (
        <Alert
          key={item.version}
          showIcon
          style={{ marginBottom: 12, overflowWrap: "anywhere" }}
          type={item.security ? "error" : "info"}
          closable={!item.security}
          onClose={() => {
            if (item.security) return;
            setNotices((items) =>
              items.filter((n) => n.version !== item.version),
            );
            try {
              localStorage.setItem(key(item.version), "1");
            } catch {
              /* session only */
            }
          }}
          title={
            <strong>
              {item.security ? t`Security update` : t`Update available`} ·{" "}
              {item.version}
            </strong>
          }
          description={
            <>
              {item.summary}
              {item.before && (
                <div style={{ marginTop: 8 }}>
                  <strong>{t`Before upgrading`}</strong>
                  <br />
                  {item.before}
                </div>
              )}
            </>
          }
        />
      ))}
    </>
  );
}
