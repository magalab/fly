import Foundation
import NetworkExtension
import os.log

/// iOS NetworkExtension Packet Tunnel Provider for Fly (tech.lury.fly.tunnel).
///
/// Important iOS constraints:
/// - Subprocess fork/exec is strictly forbidden: Go/Mihomo must run in-process via XCFramework.
/// - Memory ceiling is ~15MB-50MB: active-ios.yaml is sanitized with geodata-loader=memconservative.
final class PacketTunnelProvider: NEPacketTunnelProvider {

    private static let appGroupID = "group.tech.lury.fly"
    private static let tunAddress = "172.19.0.1"
    private static let tunSubnetMask = "255.255.255.252"
    private static let tunDNS = "172.19.0.2"
    private static let tunMTU: NSNumber = 4096

    private let logger = OSLog(subsystem: "tech.lury.fly.tunnel", category: "PacketTunnel")
    private var isRunning = false

    override func startTunnel(options: [String: NSObject]?, completionHandler: @escaping (Error?) -> Void) {
        os_log("Starting Fly PacketTunnelProvider...", log: logger, type: .info)

        guard let groupURL = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: Self.appGroupID) else {
            let err = NSError(domain: "tech.lury.fly.tunnel", code: 1, userInfo: [
                NSLocalizedDescriptionKey: "App Group container group.tech.lury.fly is unavailable"
            ])
            completionHandler(err)
            return
        }

        let configURL = groupURL.appendingPathComponent("active-ios.yaml")
        guard FileManager.default.fileExists(atPath: configURL.path) else {
            let err = NSError(domain: "tech.lury.fly.tunnel", code: 2, userInfo: [
                NSLocalizedDescriptionKey: "Missing shared config at \(configURL.path)"
            ])
            completionHandler(err)
            return
        }

        let settings = buildTunnelSettings()
        setTunnelNetworkSettings(settings) { [weak self] error in
            guard let self = self else { return }
            if let error = error {
                os_log("setTunnelNetworkSettings failed: %{public}@", log: self.logger, type: .error, error.localizedDescription)
                completionHandler(error)
                return
            }

            // Locate the utun file descriptor from packetFlow (or bridge packetFlow directly
            // to the Go embedded engine XCFramework once compiled with Xcode).
            let tunFD = self.resolveTunnelFD()
            os_log("Tunnel settings applied (tunFD=%d, config=%{public}@)", log: self.logger, type: .info, tunFD, configURL.lastPathComponent)

            // TODO(xcode-link): Call FlyCoreStartInProcess(configURL.path, tunFD) from FlyCore.xcframework.
            self.isRunning = true
            completionHandler(nil)
        }
    }

    override func stopTunnel(with reason: NEProviderStopReason, completionHandler: @escaping () -> Void) {
        os_log("Stopping Fly PacketTunnelProvider (reason=%ld)", log: logger, type: .info, reason.rawValue)
        // TODO(xcode-link): Call FlyCoreStopInProcess() from FlyCore.xcframework.
        isRunning = false
        completionHandler()
    }

    override func handleAppMessage(_ messageData: Data, completionHandler: ((Data?) -> Void)?) {
        guard let cmd = String(data: messageData, encoding: .utf8) else {
            completionHandler?(nil)
            return
        }
        switch cmd {
        case "status":
            let reply = isRunning ? "connected" : "disconnected"
            completionHandler?(reply.data(using: .utf8))
        default:
            completionHandler?(nil)
        }
    }

    private func buildTunnelSettings() -> NEPacketTunnelNetworkSettings {
        let settings = NEPacketTunnelNetworkSettings(tunnelRemoteAddress: "127.0.0.1")
        settings.mtu = Self.tunMTU

        let ipv4 = NEIPv4Settings(addresses: [Self.tunAddress], subnetMasks: [Self.tunSubnetMask])
        ipv4.includedRoutes = [NEIPv4Route.default()]
        settings.ipv4Settings = ipv4

        let dns = NEDNSSettings(servers: [Self.tunDNS])
        dns.matchDomains = [""]
        settings.dnsSettings = dns

        return settings
    }

    private func resolveTunnelFD() -> Int32 {
        if let fd = packetFlow.value(forKeyPath: "socket.fileDescriptor") as? Int32, fd > 0 {
            return fd
        }
        return -1
    }
}
