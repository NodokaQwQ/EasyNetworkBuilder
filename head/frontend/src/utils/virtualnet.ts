// Match only sanitized backend categories; unknown errors retain their diagnostics.
export function virtualnetErrorKey(error: unknown): string | undefined {
  const text = String(error);
  if (text.includes("SSH host key mismatch")) return "virtualnet.errors.host_key";
  if (text.includes("SSH authentication failed")) return "virtualnet.errors.authentication";
  if (text.includes("SSH handshake timed out")) return "virtualnet.errors.timeout";
  if (text.includes("SSH endpoint unreachable")) return "virtualnet.errors.unreachable";
  if (text.includes("SSH handshake failed")) return "virtualnet.errors.handshake";
  if (text.includes("invalid SSH private key or passphrase")) return "virtualnet.errors.private_key";
  return undefined;
}

export type VirtualnetTableRow<TPeer, TProfile> =
  | { kind: "visible"; peer: TPeer; profile?: TProfile }
  | { kind: "missing"; profile: TProfile };

// Order virtual network devices by the Servers page order (node_order ascending).
// Devices without an ENB Node are placed after all devices that already have one,
// preserving their original relative order.
export function orderVirtualnetTableRows<
  TPeer extends { id: string },
  TProfile extends { peer_id: string; node_order?: number },
>(
  visible: TPeer[],
  missing: TProfile[],
  profiles: TProfile[],
): VirtualnetTableRow<TPeer, TProfile>[] {
  const profileByPeer = new Map(profiles.map((p) => [p.peer_id, p]));
  const rows: VirtualnetTableRow<TPeer, TProfile>[] = [
    ...visible.map((peer) => ({
      kind: "visible" as const,
      peer,
      profile: profileByPeer.get(peer.id),
    })),
    ...missing.map((profile) => ({
      kind: "missing" as const,
      profile,
    })),
  ];
  return rows.sort((a, b) => {
    const orderA = a.profile?.node_order;
    const orderB = b.profile?.node_order;
    const hasA = typeof orderA === "number";
    const hasB = typeof orderB === "number";
    if (hasA && hasB) return orderA - orderB;
    if (hasA) return -1;
    if (hasB) return 1;
    return 0;
  });
}
