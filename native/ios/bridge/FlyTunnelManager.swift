import Foundation
import NetworkExtension

/// Host-app manager for configuring and controlling Fly's iOS Packet Tunnel
/// (tech.lury.fly.tunnel) from the main Fly iOS app (tech.lury.fly).
final class FlyTunnelManager {
    static let shared = FlyTunnelManager()

    private let tunnelBundleID = "tech.lury.fly.tunnel"
    private let appGroupID = "group.tech.lury.fly"
    private var manager: NETunnelProviderManager?

    private init() {}

    /// Writes the memory-safe sanitized YAML into the shared App Group container so
    /// PacketTunnelProvider can read it inside the sandboxed extension.
    func writeSharedConfig(_ yamlData: Data) throws -> URL {
        guard let groupURL = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: appGroupID) else {
            throw NSError(domain: "tech.lury.fly", code: 10, userInfo: [
                NSLocalizedDescriptionKey: "App Group group.tech.lury.fly not configured"
            ])
        }
        let target = groupURL.appendingPathComponent("active-ios.yaml")
        try yamlData.write(to: target, options: .atomic)
        return target
    }

    /// Loads or creates the system VPN configuration for Fly and starts the tunnel.
    func startTunnel(completion: @escaping (Error?) -> Void) {
        loadOrCreateManager { [weak self] mgr, error in
            if let error = error {
                completion(error)
                return
            }
            guard let mgr = mgr else {
                completion(NSError(domain: "tech.lury.fly", code: 11, userInfo: [NSLocalizedDescriptionKey: "No VPN manager"]))
                return
            }
            self?.manager = mgr
            do {
                try (mgr.connection as? NETunnelProviderSession)?.startTunnel(options: nil)
                completion(nil)
            } catch {
                completion(error)
            }
        }
    }

    func stopTunnel() {
        (manager?.connection as? NETunnelProviderSession)?.stopTunnel()
    }

    private func loadOrCreateManager(completion: @escaping (NETunnelProviderManager?, Error?) -> Void) {
        NETunnelProviderManager.loadAllFromPreferences { [weak self] managers, error in
            if let error = error {
                completion(nil, error)
                return
            }
            guard let self = self else { return }

            let mgr = managers?.first(where: {
                ($0.protocolConfiguration as? NETunnelProviderProtocol)?.providerBundleIdentifier == self.tunnelBundleID
            }) ?? NETunnelProviderManager()

            let proto = NETunnelProviderProtocol()
            proto.providerBundleIdentifier = self.tunnelBundleID
            proto.serverAddress = "Fly"
            mgr.protocolConfiguration = proto
            mgr.localizedDescription = "Fly"
            mgr.isEnabled = true

            mgr.saveToPreferences { saveErr in
                if let saveErr = saveErr {
                    completion(nil, saveErr)
                    return
                }
                mgr.loadFromPreferences { loadErr in
                    completion(loadErr == nil ? mgr : nil, loadErr)
                }
            }
        }
    }
}
