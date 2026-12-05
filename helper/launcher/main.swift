// Koati.app's own program. launchd runs it at login, and it hands over to
// the Go helper (~/.koati/koati-helper watch) straight away. It also asks
// macOS to run it at login through SMAppService, so Login Items shows the
// item as Koati, with its icon, rather than a bare program.
//
//   Koati [watch] | register | unregister | status | settings
//
// The Mac pins a login item to the exact program it first saw when the app
// isn't signed with a developer's ID. This one stays the same from version to
// version, so a new helper is never refused; the helper it starts can change.
//
// Built by build.sh into a universal program the Go helper carries.
import Foundation
import ServiceManagement

func home() -> String {
    if let dir = ProcessInfo.processInfo.environment["KOATI_HELPER_HOME"], !dir.isEmpty { return dir }
    return NSHomeDirectory() + "/.koati"
}

let service = SMAppService.agent(plistName: "app.koati.helper.plist")

func name(_ status: SMAppService.Status) -> String {
    switch status {
    case .notRegistered: return "not-registered"
    case .enabled: return "enabled"
    case .requiresApproval: return "requires-approval"
    case .notFound: return "not-found"
    @unknown default: return "unknown"
    }
}

let command = CommandLine.arguments.dropFirst().first ?? "watch"
if command == "watch" {
    let helper = home() + "/koati-helper"
    let args = [helper, "watch"].map { strdup($0) } + [nil]
    execv(helper, args)
    FileHandle.standardError.write("couldn't start \(helper): \(String(cString: strerror(errno)))\n".data(using: .utf8)!)
    exit(78)
}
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
        FileHandle.standardError.write("usage: Koati [watch|register|unregister|status|settings]\n".data(using: .utf8)!)
        exit(2)
    }
    print(name(service.status))
} catch {
    print(name(service.status))
    FileHandle.standardError.write("\(error.localizedDescription)\n".data(using: .utf8)!)
    exit(1)
}
