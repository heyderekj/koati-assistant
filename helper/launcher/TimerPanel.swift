import AppKit
import CryptoKit
import QuartzCore
import Security

private struct Stopwatch: Decodable {
    struct Running: Decodable {
        struct Card: Decodable { let title: String }
        let id: Int
        let startedAt: Date
        let card: Card?
    }

    struct Unattached: Decodable {
        let id: Int?
        let seconds: Int
    }

    struct Budget: Decodable {
        struct Quote: Decodable {
            let quoted: Int?
            let reported: Int
        }
        let task: Quote
        let project: Quote
    }

    let running: Running?
    let unattached: Unattached?
    let budget: Budget?
    let workspaceId: Int?
}

private struct TimerRequestError: Error {
    let status: Int
    let message: String?
}

private final class TimerHTTP: NSObject, URLSessionTaskDelegate, Sendable {
    func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        willPerformHTTPRedirection response: HTTPURLResponse,
        newRequest request: URLRequest,
        completionHandler: @escaping @Sendable (URLRequest?) -> Void
    ) {
        completionHandler(nil)
    }
}

private struct TimerClient {
    let origin: URL

    static func configuration() -> URL {
        let arguments = CommandLine.arguments
        let index = arguments.firstIndex(of: "--server")
        let configured = index.flatMap { arguments.indices.contains($0 + 1) ? arguments[$0 + 1] : nil }
            ?? Bundle.main.object(forInfoDictionaryKey: "KoatiTimerURL") as? String
            ?? "https://koati.app"
        if let url = URL(string: configured), let host = url.host,
           url.user == nil, url.password == nil, url.path.isEmpty || url.path == "/",
           url.query == nil, url.fragment == nil,
           url.scheme == "https" || (url.scheme == "http" && ["localhost", "127.0.0.1", "::1", "[::1]"].contains(host)) {
            return url
        }
        return URL(string: "https://koati.app")!
    }

    private static let session: URLSession = {
        let config = URLSessionConfiguration.ephemeral
        config.httpShouldSetCookies = false
        config.timeoutIntervalForRequest = 10
        return URLSession(configuration: config, delegate: TimerHTTP(), delegateQueue: nil)
    }()

    func request<T: Decodable>(
        _ path: String = "", token: String? = nil, body: [String: Any]? = nil
    ) async throws -> T? {
        var request = URLRequest(url: origin.appendingPathComponent("api/desktop/time" + path))
        request.cachePolicy = .reloadIgnoringLocalCacheData
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        if let token { request.setValue("Bearer " + token, forHTTPHeaderField: "Authorization") }
        if let body {
            request.httpMethod = "POST"
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
            request.httpBody = try JSONSerialization.data(withJSONObject: body)
        }
        let (data, response) = try await Self.session.data(for: request)
        let status = (response as? HTTPURLResponse)?.statusCode ?? 0
        if status == 202 { return nil }
        guard status == 200 else {
            let details = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any]
            throw TimerRequestError(status: status, message: details?["message"] as? String)
        }
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        decoder.dateDecodingStrategy = .iso8601
        return try decoder.decode(T.self, from: data)
    }
}

private struct TimerKeychain {
    let account: String

    private var query: [String: Any] {
        [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: (Bundle.main.bundleIdentifier ?? "app.koati.helper") + ".desktop-time",
            kSecAttrAccount as String: account,
        ]
    }

    func read() -> String? {
        var result: CFTypeRef?
        var query = query
        query[kSecReturnData as String] = true
        guard SecItemCopyMatching(query as CFDictionary, &result) == errSecSuccess,
              let data = result as? Data else { return nil }
        return String(data: data, encoding: .utf8)
    }

    func save(_ token: String) -> Bool {
        let value = [kSecValueData as String: Data(token.utf8)]
        let result = SecItemUpdate(query as CFDictionary, value as CFDictionary)
        if result == errSecItemNotFound {
            return SecItemAdd(query.merging(value) { original, _ in original } as CFDictionary, nil) == errSecSuccess
        }
        return result == errSecSuccess
    }

    func clear() {
        SecItemDelete(query as CFDictionary)
    }
}

private enum TimerCorner: String, CaseIterable {
    case topLeft = "Top left"
    case topRight = "Top right"
    case bottomLeft = "Bottom left"
    case bottomRight = "Bottom right"

    func origin(of size: NSSize, in screen: NSRect) -> NSPoint {
        let inset: CGFloat = 16
        let left = self == .topLeft || self == .bottomLeft
        let top = self == .topLeft || self == .topRight
        return NSPoint(x: left ? screen.minX + inset : screen.maxX - size.width - inset,
                       y: top ? screen.maxY - size.height - inset : screen.minY + inset)
    }
}

@MainActor
private final class TimerGlass: NSView {
    var fraction: Double = 0 {
        didSet { if oldValue != fraction { needsDisplay = true } }
    }

    override func draw(_ dirtyRect: NSRect) {
        let face = NSRect(x: 2, y: 2, width: 20, height: 20)
        let crown = NSRect(x: 9, y: 23, width: 6, height: 4)
        drawGlass(
            NSBezierPath(ovalIn: face),
            from: color(0.73, 0.65, 1), to: color(0.44, 0.33, 0.83)
        )
        drawGlass(
            NSBezierPath(roundedRect: crown, xRadius: 1.6, yRadius: 1.6),
            from: color(1, 0.81, 0.56), to: color(0.94, 0.47, 0.17)
        )
        guard fraction > 0 else { return }
        let center = NSPoint(x: face.midX, y: face.midY)
        let wedge = NSBezierPath()
        wedge.move(to: center)
        wedge.appendArc(withCenter: center, radius: 10, startAngle: 90, endAngle: 90 - 360 * fraction, clockwise: true)
        wedge.close()
        NSColor.white.withAlphaComponent(0.4).setFill()
        wedge.fill()
    }

    private func drawGlass(_ path: NSBezierPath, from: NSColor, to: NSColor) {
        NSGradient(starting: to, ending: from)?.draw(in: path, angle: 76)
    }

    private func color(_ red: CGFloat, _ green: CGFloat, _ blue: CGFloat) -> NSColor {
        NSColor(srgbRed: red, green: green, blue: blue, alpha: 1)
    }
}

@MainActor
private final class TimerWindow: NSPanel {
    override var canBecomeKey: Bool { true }
}

@MainActor
private final class TimerApp: NSObject, NSApplicationDelegate, NSMenuDelegate, NSWindowDelegate {
    private struct Pairing {
        let secret: String
        let challenge: String
        let expiresAt: Date
        var code: String { String(challenge.prefix(6)).uppercased() }
    }

    private struct Grant: Decodable { let token: String }

    private let client = TimerClient(origin: TimerClient.configuration())
    private lazy var keychain = TimerKeychain(account: client.origin.absoluteString)
    private lazy var panel = TimerWindow(contentRect: NSRect(x: 0, y: 0, width: 230, height: 50),
                                         styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
    private var item: NSStatusItem?
    private let bar = NSStackView()
    private let center = NSStackView()
    private lazy var centerWidth = center.widthAnchor.constraint(equalToConstant: 100)
    private let leftInset: CGFloat = 12
    private let rightInset: CGFloat = 8
    private let controlSpacing: CGFloat = 5
    private let mark = TimerGlass()
    private let clock = NSTextField(labelWithString: "0:00:00")
    private let hint = NSTextField(wrappingLabelWithString: "")
    private lazy var statusCard = NSPanel(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel],
                                          backing: .buffered, defer: false)
    private var statusDestination: NSRect?
    private var statusTransition = 0
    private let status = NSTextField(labelWithString: "")
    private var menuTime: String?
    private lazy var action = icon("play.fill", "Start timer", #selector(changeClock))
    private lazy var attach = icon("paperclip", "Attach time in Koati", #selector(openAttachment))
    private lazy var open = icon("arrow.up.right", "Open Time in Koati", #selector(openTime))
    private lazy var pair = NSButton(title: "", target: self, action: #selector(connect))
    private lazy var pairWidth = pair.widthAnchor.constraint(equalToConstant: 80)
    private var token: String?
    private var stopwatch: Stopwatch?
    private var pairing: Pairing?
    private var message: String?
    private var pairingInFlight = false
    private var refreshTask: Task<Void, Never>?
    private var command: String?
    private var lastConfirmed: Date?
    private var stale = false
    private var pulse = 0
    private var ticker: Timer?

    func applicationDidFinishLaunching(_ notification: Notification) {
        token = keychain.read()
        configurePanel()
        let item = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
        item.button?.imagePosition = .imageOnly
        item.button?.toolTip = "Koati Timer"
        let menu = NSMenu()
        menu.autoenablesItems = false
        menu.delegate = self
        item.menu = menu
        self.item = item

        NotificationCenter.default.addObserver(self, selector: #selector(place), name: NSApplication.didChangeScreenParametersNotification, object: nil)
        show()
        refresh()
        ticker = Timer(timeInterval: 1, target: self, selector: #selector(tick), userInfo: nil, repeats: true)
        if let ticker { RunLoop.main.add(ticker, forMode: .common) }
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        show()
        return true
    }

    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.removeAllItems()
        add(panel.isVisible ? "Hide timer" : "Show timer", #selector(toggle), to: menu)
        if stopwatch != nil {
            add(clockAction, #selector(changeClock), to: menu).isEnabled = command == nil
            if stopwatch?.unattached != nil {
                add("Attach time in Koati", #selector(openAttachment), to: menu)
            }
        }
        add("Open Time in Koati", #selector(openTime), to: menu)

        let positions = NSMenu()
        for position in TimerCorner.allCases {
            let choice = add(position.rawValue, #selector(move(_:)), to: positions)
            choice.representedObject = position.rawValue
            choice.state = position == corner ? .on : .off
        }
        let placement = NSMenuItem(title: "Position", action: nil, keyEquivalent: "")
        placement.submenu = positions
        menu.addItem(placement)

        let connection = token == nil ? "Connect to Koati" : "Manage connection"
        add(connection, token == nil ? #selector(connect) : #selector(openSettings), to: menu)
        menu.addItem(.separator())
        add("Quit Koati Timer", #selector(quit), to: menu)
    }

    @discardableResult
    private func add(_ title: String, _ action: Selector, to menu: NSMenu) -> NSMenuItem {
        let entry = menu.addItem(withTitle: title, action: action, keyEquivalent: "")
        entry.target = self
        return entry
    }

    private var corner: TimerCorner {
        UserDefaults.standard.string(forKey: "TimerCorner").flatMap(TimerCorner.init(rawValue:)) ?? .bottomRight
    }

    @objc private func place() {
        guard let bounds = (panel.screen ?? NSScreen.main ?? NSScreen.screens.first)?.visibleFrame else { return }
        panel.setFrameOrigin(corner.origin(of: panel.frame.size, in: bounds))
        layoutStatusCard()
    }

    func windowDidMove(_ notification: Notification) {
        layoutStatusCard()
    }

    @objc private func move(_ sender: NSMenuItem) {
        guard let position = sender.representedObject as? String else { return }
        UserDefaults.standard.set(position, forKey: "TimerCorner")
        show()
    }

    private func show() {
        render()
        place()
        panel.orderFrontRegardless()
        layoutStatusCard()
    }

    @objc private func toggle() {
        panel.isVisible ? hide() : show()
    }

    @objc private func hide() {
        panel.orderOut(nil)
        layoutStatusCard()
    }
    @objc private func quit() { NSApp.terminate(nil) }

    private func icon(_ symbol: String, _ label: String, _ selector: Selector) -> NSButton {
        let button = NSButton(image: NSImage(systemSymbolName: symbol, accessibilityDescription: label)!, target: self, action: selector)
        button.isBordered = false
        button.contentTintColor = .white
        button.toolTip = label
        button.setAccessibilityLabel(label)
        button.widthAnchor.constraint(equalToConstant: 28).isActive = true
        button.heightAnchor.constraint(equalToConstant: 30).isActive = true
        return button
    }

    private func configurePanel() {
        panel.level = .floating
        panel.isOpaque = false
        panel.backgroundColor = .clear
        panel.hasShadow = true
        panel.hidesOnDeactivate = false
        panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .ignoresCycle]
        panel.isMovableByWindowBackground = true
        panel.title = "Koati Timer"
        panel.delegate = self
        configureStatusCard()

        let content = NSView(frame: NSRect(origin: .zero, size: panel.frame.size))
        panel.contentView = TimerAppearance.backdrop(content: content)

        mark.widthAnchor.constraint(equalToConstant: 24).isActive = true
        mark.heightAnchor.constraint(equalToConstant: 29).isActive = true

        clock.font = .monospacedDigitSystemFont(ofSize: 22, weight: .semibold)
        clock.textColor = .white
        status.font = .systemFont(ofSize: 13, weight: .semibold)
        status.textColor = .white
        status.lineBreakMode = .byTruncatingTail
        center.orientation = .vertical
        center.alignment = .leading
        center.spacing = 1
        center.detachesHiddenViews = true
        [clock, status].forEach { center.addArrangedSubview($0) }
        centerWidth.isActive = true
        status.trailingAnchor.constraint(lessThanOrEqualTo: center.trailingAnchor).isActive = true

        let close = icon("xmark", "Hide timer", #selector(hide))
        close.contentTintColor = .white.withAlphaComponent(0.72)
        TimerAppearance.accent(action)
        TimerAppearance.accent(attach)
        pair.isBordered = false
        pair.heightAnchor.constraint(equalToConstant: 30).isActive = true
        pairWidth.isActive = true
        TimerAppearance.accent(pair)

        bar.orientation = .horizontal
        bar.alignment = .centerY
        bar.spacing = controlSpacing
        bar.detachesHiddenViews = true
        bar.translatesAutoresizingMaskIntoConstraints = false
        [mark, center, pair, action, attach, open, close].forEach { bar.addArrangedSubview($0) }
        content.addSubview(bar)
        NSLayoutConstraint.activate([
            bar.leadingAnchor.constraint(equalTo: content.leadingAnchor, constant: leftInset),
            bar.trailingAnchor.constraint(equalTo: content.trailingAnchor, constant: -rightInset),
            bar.centerYAnchor.constraint(equalTo: content.centerYAnchor),
        ])
    }

    private func configureStatusCard() {
        statusCard.title = "Koati Timer Status"
        statusCard.isOpaque = false
        statusCard.backgroundColor = .clear
        statusCard.hasShadow = true
        statusCard.ignoresMouseEvents = true
        statusCard.hidesOnDeactivate = false
        statusCard.level = panel.level
        statusCard.collectionBehavior = panel.collectionBehavior

        let content = NSView()
        statusCard.contentView = TimerAppearance.backdrop(content: content, radius: 13)
        hint.font = .systemFont(ofSize: 11, weight: .medium)
        hint.translatesAutoresizingMaskIntoConstraints = false
        content.addSubview(hint)
        NSLayoutConstraint.activate([
            hint.leadingAnchor.constraint(equalTo: content.leadingAnchor, constant: 11),
            hint.trailingAnchor.constraint(equalTo: content.trailingAnchor, constant: -11),
            hint.centerYAnchor.constraint(equalTo: content.centerYAnchor),
        ])
    }

    private func layoutStatusCard() {
        let face = panel.frame
        let width = max(1, face.width - 12)
        let textWidth = max(1, width - 22)
        let textSize = (hint.stringValue as NSString).boundingRect(
            with: NSSize(width: textWidth, height: .greatestFiniteMagnitude),
            options: [.usesLineFragmentOrigin, .usesFontLeading],
            attributes: [.font: hint.font ?? NSFont.systemFont(ofSize: 11)]
        )
        hint.preferredMaxLayoutWidth = textWidth
        let height = max(29, ceil(textSize.height) + 14)
        let tucked = NSRect(x: face.minX + 6, y: face.midY - height / 2, width: width, height: height)
        let bounds = (panel.screen ?? NSScreen.main)?.visibleFrame
        let goesUp = face.midY < (bounds?.midY ?? face.midY + 1)
        let expanded = NSRect(
            x: tucked.minX,
            y: goesUp ? face.maxY + 4 : face.minY - height - 4,
            width: width,
            height: height
        )
        let visible = panel.isVisible && !hint.stringValue.isEmpty
        let destination = visible ? expanded : nil
        guard destination != statusDestination else { return }
        statusDestination = destination
        statusTransition += 1
        let transition = statusTransition

        if visible && statusCard.parent == nil {
            statusCard.setFrame(tucked, display: true)
            panel.addChildWindow(statusCard, ordered: .below)
        }

        // The child stays ordered behind the face throughout the slide and moves with it when dragged.
        let duration = !panel.isVisible || NSWorkspace.shared.accessibilityDisplayShouldReduceMotion ? 0.0 : 0.19
        NSAnimationContext.runAnimationGroup { context in
            context.duration = duration
            context.timingFunction = CAMediaTimingFunction(name: visible ? .easeOut : .easeIn)
            statusCard.animator().setFrame(destination ?? tucked, display: true)
        } completionHandler: { [weak self] in
            MainActor.assumeIsolated {
                guard let self, self.statusTransition == transition, self.statusDestination == nil else { return }
                self.panel.removeChildWindow(self.statusCard)
                self.statusCard.orderOut(nil)
            }
        }
    }

    private func fitPanel() {
        let labels = center.arrangedSubviews.filter { !$0.isHidden }
        let textWidth = labels.map { $0.intrinsicContentSize.width }.max() ?? 0
        centerWidth.constant = ceil(min(textWidth, 148))
        pairWidth.constant = ceil(pair.attributedTitle.size().width) + 22
        let visible = bar.arrangedSubviews.filter { !$0.isHidden }
        let rowWidth = visible.reduce(CGFloat.zero) { width, view in
            if view === center { return width + centerWidth.constant }
            if view === mark { return width + 24 }
            if view === pair { return width + pairWidth.constant }
            return width + 28
        }
        let width = leftInset + rowWidth + CGFloat(visible.count - 1) * controlSpacing + rightInset
        let current = panel.frame
        guard current.width != width else { return }
        let right = corner == .topRight || corner == .bottomRight
        let origin = right ? current.maxX - width : current.minX
        let bounds = panel.screen?.visibleFrame
        let x = bounds.map { max($0.minX, min(origin, $0.maxX - width)) } ?? origin
        panel.setFrame(NSRect(x: x, y: current.minY, width: width, height: current.height), display: true)
    }

    @objc private func openTime() {
        openTimeInBrowser(entry: nil)
    }

    @objc private func openAttachment() {
        openTimeInBrowser(entry: stopwatch?.unattached?.id)
    }

    private func openTimeInBrowser(entry: Int?) {
        var target = URLComponents(url: client.origin.appendingPathComponent("work"), resolvingAgainstBaseURL: false)
        var query = [URLQueryItem(name: "side", value: "time")]
        if let entry {
            query.append(URLQueryItem(name: "attach_time", value: String(entry)))
            if let workspace = stopwatch?.workspaceId {
                query.append(URLQueryItem(name: "time_workspace", value: String(workspace)))
            }
        }
        target?.queryItems = query
        if let url = target?.url { NSWorkspace.shared.open(url) }
    }

    @objc private func openSettings() {
        NSWorkspace.shared.open(client.origin.appendingPathComponent("settings/time"))
    }

    @objc private func connect() {
        guard token == nil else { return }
        if pairing == nil {
            let secret = (UUID().uuidString + UUID().uuidString).replacingOccurrences(of: "-", with: "").lowercased()
            let challenge = SHA256.hash(data: Data(secret.utf8)).map { String(format: "%02x", $0) }.joined()
            pairing = Pairing(secret: secret, challenge: challenge, expiresAt: Date().addingTimeInterval(300))
        }
        guard let pairing else { return }
        message = nil
        show()
        var target = URLComponents(url: client.origin.appendingPathComponent("settings/time"), resolvingAgainstBaseURL: false)
        target?.queryItems = [URLQueryItem(name: "timer_device", value: pairing.challenge)]
        if let url = target?.url { NSWorkspace.shared.open(url) }
        refresh()
    }

    @objc private func tick() {
        pulse += 1
        render()
        if pulse.isMultiple(of: 5) { refresh() }
    }

    private func refresh() {
        guard !pairingInFlight, command == nil, refreshTask == nil else { return }
        if let token {
            refreshTask = Task {
                await updateClock(token: token)
                if !Task.isCancelled {
                    refreshTask = nil
                    render()
                }
            }
        } else if let pairing {
            guard pairing.expiresAt > Date() else {
                self.pairing = nil
                message = "Code expired. Try again."
                render()
                return
            }
            pairingInFlight = true
            Task {
                defer { pairingInFlight = false; render() }
                do {
                    let grant: Grant? = try await client.request("/pair", body: ["secret": pairing.secret])
                    if let grant {
                        self.pairing = nil
                        let saved = keychain.save(grant.token)
                        token = grant.token
                        message = saved ? nil : "Connected for this session"
                    }
                } catch let error as TimerRequestError where [403, 409, 410].contains(error.status) {
                    self.pairing = nil
                    message = "Code expired. Try again."
                } catch {
                    // Recheck the same approval after a temporary network error.
                }
            }
        }
    }

    private var clockAction: String {
        if let command { return command == "/stop" ? "Stopping…" : "Starting…" }
        return stopwatch?.running == nil ? "Start timer" : "Stop timer"
    }

    @objc private func changeClock() {
        guard let token, let stopwatch, command == nil else { return }
        let running = stopwatch.running
        let path = running == nil ? "/start" : "/stop"
        let body = running.map { ["id": $0.id] } ?? [:]
        refreshTask?.cancel()
        refreshTask = nil
        command = path
        render()
        Task {
            await updateClock(token: token, path: path, body: body)
            command = nil
            render()
        }
    }

    private func updateClock(token: String, path: String = "", body: [String: Any]? = nil) async {
        do {
            let next: Stopwatch? = try await client.request(path, token: token, body: body)
            guard !Task.isCancelled else { return }
            stopwatch = next
            lastConfirmed = Date()
            stale = false
            message = nil
        } catch {
            guard !Task.isCancelled else { return }
            if let error = error as? TimerRequestError {
                switch error.status {
                case 401, 403:
                    keychain.clear()
                    self.token = nil
                    stopwatch = nil
                    message = "Reconnect to Koati"
                    return
                case 409:
                    if error.message == "A timer is running in another workspace." {
                        message = error.message
                    } else {
                        stopwatch = nil
                        message = "Switch back to your workspace"
                    }
                    return
                default:
                    break
                }
            }
            stale = true
            if path == "/start" {
                message = "Couldn’t confirm Start"
            } else if path == "/stop" {
                message = "Couldn’t confirm Stop"
            } else if lastConfirmed != nil {
                message = "Showing last confirmed time"
            } else {
                message = "Can’t reach Koati"
            }
        }
    }

    private func render() {
        let connected = token != nil
        let running = stopwatch?.running
        let nowForClock = stale ? (lastConfirmed ?? Date()) : Date()
        let elapsed = max(0, running.map { Int(nowForClock.timeIntervalSince($0.startedAt)) } ?? stopwatch?.unattached?.seconds ?? 0)
        clock.stringValue = String(format: "%d:%02d:%02d", elapsed / 3600, elapsed / 60 % 60, elapsed % 60)
        let displayTime = running != nil || stopwatch?.unattached != nil ? clock.stringValue : ""
        if let button = item?.button, menuTime != displayTime {
            menuTime = displayTime
            button.image = TimerAppearance.menuImage(time: displayTime)
        }
        let accessibleTime = displayTime.isEmpty ? "Koati Timer" : "Koati Timer, " + displayTime
        item?.button?.setAccessibilityLabel(stale ? accessibleTime + ", last confirmed" : accessibleTime)
        let now = Calendar.current.dateComponents([.hour, .minute], from: Date())
        mark.fraction = running == nil ? Double((now.hour ?? 0) % 12 * 60 + (now.minute ?? 0)) / 720 : Double(elapsed % 3600) / 3600
        clock.isHidden = !connected
        status.isHidden = connected
        status.stringValue = pairing.map { "Code " + $0.code } ?? "Koati Timer"
        pair.isHidden = connected
        let pairTitle = pairing == nil ? "Connect" : "Open Koati"
        if pair.attributedTitle.string != pairTitle || pair.attributedTitle.length == 0 {
            pair.attributedTitle = NSAttributedString(
                string: pairTitle,
                attributes: [.font: NSFont.systemFont(ofSize: 12, weight: .semibold), .foregroundColor: NSColor.white]
            )
        }
        let offersAttachment = running == nil && command == nil && stopwatch?.unattached != nil
        action.isHidden = !connected || offersAttachment
        action.isEnabled = stopwatch != nil && command == nil
        let symbol = command == nil ? (running == nil ? "play.fill" : "stop.fill") : "ellipsis"
        action.image = NSImage(systemSymbolName: symbol, accessibilityDescription: clockAction)
        action.setAccessibilityLabel(clockAction)
        action.toolTip = clockAction
        attach.isHidden = !connected || !offersAttachment
        open.isHidden = !connected || !attach.isHidden

        let warning = stopwatch?.budget.flatMap { budget -> (String, NSColor)? in
            let quotes = [("Task", budget.task), ("Project", budget.project)].compactMap { name, scope -> (String, Int)? in
                guard let quoted = scope.quoted else { return nil }
                let total = scope.reported + elapsed / 60
                return total > quoted ? (name, 2) : Double(total) >= Double(quoted) * 0.8 ? (name, 1) : nil
            }
            guard let highest = quotes.map({ $0.1 }).max() else { return nil }
            let scope = quotes.filter { $0.1 == highest }.map { $0.0 }.joined(separator: " & ")
            return (scope + (highest == 2 ? " over quote" : " near quote"), highest == 2 ? .systemRed : .systemOrange)
        }
        let pairingHint = pairing == nil ? nil : "Match this code in Koati"
        hint.stringValue = (command == nil ? nil : clockAction) ?? message ?? pairingHint ?? warning?.0 ?? running?.card?.title ?? ""
        hint.textColor = message == nil || command != nil ? warning?.1 ?? .white.withAlphaComponent(0.88) : .systemOrange
        fitPanel()
        layoutStatusCard()
    }
}

@MainActor
func runTimerPanel() {
    let application = NSApplication.shared
    let delegate = TimerApp()
    application.setActivationPolicy(.accessory)
    application.delegate = delegate
    withExtendedLifetime(delegate) { application.run() }
}
