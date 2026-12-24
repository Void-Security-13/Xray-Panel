import { message } from 'antd';

import ClientFormModal from '@/pages/clients/ClientFormModal';
import type { ClientRecord } from '@/schemas/client';

import { call, type Client, type Me } from './api';

interface Props {
  me: Me;
  client: Client | null;
  groups: string[];
  onClose: () => void;
  reload: () => void;
}

type FormClient = Record<string, unknown>;

// The reseller API names a few fields differently from the admin one.
function fields(form: FormClient) {
  const { email, totalGB, id, limitIp: _limitIp, tgId: _tgId, ...same } = form;
  return { ...same, name: email, totalBytes: totalGB, uuid: id };
}

function record(client: Client): ClientRecord {
  const { id: _id, totalBytes, expiryMs, inboundIds: _inboundIds, ...same } = client;
  return { ...same, totalGB: totalBytes, expiryTime: expiryMs };
}

// The admin's own client form, saving through the reseller API.
export default function ClientForm({ me, client, groups, onClose, reload }: Props) {
  const [messageApi, context] = message.useMessage();
  const allowed = me.inbounds.map((i) => i.id);

  const send = async (path: string, body: object) => {
    const reply = await call(path, body);
    if (reply.success) reload();
    else messageApi.error(reply.msg);
    return reply;
  };

  return (
    <>
      {context}
      <ClientFormModal
        open
        noReverseTag
        mode={client ? 'edit' : 'add'}
        client={client ? record(client) : null}
        inbounds={me.inbounds}
        attachedIds={client?.inboundIds || []}
        groups={groups}
        onOpenChange={(open) => { if (!open) onClose(); }}
        resetTraffic={client ? () => send(`clients/reset/${client.id}`, {}) : undefined}
        save={(payload, meta) => {
          if (!meta.isEdit) {
            const { client: added, inboundIds } = payload as { client: FormClient; inboundIds: number[] };
            return send('clients/add', { ...fields(added), inbounds: inboundIds });
          }
          // Inbounds the admin attached stay as they are and are not sent.
          const inbounds = [...(client?.inboundIds || []), ...meta.attach]
            .filter((id) => allowed.includes(id) && !meta.detach.includes(id));
          return send(`clients/update/${client?.id}`, { ...fields(payload as FormClient), inbounds });
        }}
      />
    </>
  );
}
