// launchd calls "watch" explicitly. Opening the app shows the Koati timer.
// Built by build.sh into the universal executable the Go helper carries.
import Foundation
import ServiceManagement

func home() -> String {
    if let dir = ProcessInfo.processInfo.environment["KOATI_HELPER_HOME"], !dir.isEmpty { return dir }
    return NSHomeDirectory() + "/.koati"
}

func name(_ status: SMAppService.Status) -> String {
    switch status {
    case .notRegistered: return "not-registered"
    case .enabled: return "enabled"
    case .requiresApproval: return "requires-approval"
    case .notFound: return "not-found"
    @unknown default: return "unknown"
    }
}

let command = CommandLine.arguments.dropFirst().first ?? "timer"
if command == "timer" {
    MainActor.assumeIsolated { runTimerPanel() }
    exit(0)
}
if command == "watch" {
    let helper = home() + "/koati-helper"
    let args = [helper, "watch"].map { strdup($0) } + [nil]
    execv(helper, args)
    FileHandle.standardError.write("couldn't start \(helper): \(String(cString: strerror(errno)))\n".data(using: .utf8)!)
    exit(78)
}
let service = SMAppService.agent(plistName: "app.koati.helper.plist")
do {
    switch command {
    case "register":
        try service.register()
    case "unregister":
        try service.unregister()
    case "settings":
        SMAppService.openSystemSettingsLoginItems()
    case "status":
        break
    default:
        FileHandle.standardError.write("usage: Koati [timer|watch|register|unregister|status|settings]\n".data(using: .utf8)!)
        exit(2)
    }
    print(name(service.status))
} catch {
    print(name(service.status))
    FileHandle.standardError.write("\(error.localizedDescription)\n".data(using: .utf8)!)
    exit(1)
}
