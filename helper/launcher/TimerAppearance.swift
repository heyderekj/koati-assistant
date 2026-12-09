import AppKit

@MainActor
enum TimerAppearance {
    static func backdrop(content: NSView, radius: CGFloat = 20) -> NSView {
        let backdrop: NSView
        if #available(macOS 26.0, *) {
            let glass = NSGlassEffectView()
            glass.cornerRadius = radius
            glass.style = .regular
            glass.tintColor = NSColor(srgbRed: 0.25, green: 0.19, blue: 0.38, alpha: 0.24)
            glass.contentView = content
            backdrop = glass
        } else {
            let glass = NSVisualEffectView()
            glass.material = .hudWindow
            glass.blendingMode = .behindWindow
            glass.state = .active
            glass.wantsLayer = true
            glass.layer?.cornerRadius = radius
            glass.layer?.masksToBounds = true
            glass.layer?.borderColor = NSColor.white.withAlphaComponent(0.15).cgColor
            glass.layer?.borderWidth = 1
            content.frame = glass.bounds
            content.autoresizingMask = [.width, .height]
            glass.addSubview(content)
            backdrop = glass
        }
        backdrop.appearance = NSAppearance(named: .darkAqua)
        return backdrop
    }

    static func accent(_ button: NSButton) {
        button.wantsLayer = true
        button.layer?.cornerRadius = 11
        button.layer?.backgroundColor = NSColor(srgbRed: 0.66, green: 0.52, blue: 1, alpha: 0.26).cgColor
        button.layer?.borderColor = NSColor(srgbRed: 0.88, green: 0.82, blue: 1, alpha: 0.24).cgColor
        button.layer?.borderWidth = 1
    }

    static func menuImage(time: String) -> NSImage {
        let font = NSFont.monospacedDigitSystemFont(ofSize: 12, weight: .semibold)
        let title = NSAttributedString(string: time, attributes: [.font: font, .foregroundColor: NSColor.black])
        let textSize = title.size()
        let markSize: CGFloat = 15
        let hasTime = !time.isEmpty
        let width = hasTime ? 23 + ceil(textSize.width) + 14 : markSize
        let image = NSImage(size: NSSize(width: width, height: 20), flipped: false) { _ in
            guard let context = NSGraphicsContext.current?.cgContext else { return false }
            drawKoatiMark(in: NSRect(x: 0, y: 2.5, width: markSize, height: markSize), context: context)
            if hasTime {
                let pill = NSBezierPath(roundedRect: NSRect(x: 22.5, y: 0.5, width: width - 23, height: 19), xRadius: 9.5, yRadius: 9.5)
                NSColor.black.withAlphaComponent(0.11).setFill()
                pill.fill()
                NSColor.black.withAlphaComponent(0.17).setStroke()
                pill.lineWidth = 1
                pill.stroke()
                title.draw(at: NSPoint(x: 30, y: floor((20 - textSize.height) / 2)))
            }
            return true
        }
        // The menu bar selects the foreground; partial alpha gives the chip a softer fill.
        image.isTemplate = true
        return image
    }

    // The four tiles in helper/icon/AppIcon.svg, without the linen or color.
    private static func drawKoatiMark(in rect: NSRect, context: CGContext) {
        let left = CGPath(roundedRect: CGRect(x: 0, y: 0, width: 292, height: 292), cornerWidth: 58, cornerHeight: 58, transform: nil)
        let right = CGMutablePath()
        right.move(to: CGPoint(x: 372, y: 0))
        right.addLine(to: CGPoint(x: 540, y: 0))
        right.addCurve(to: CGPoint(x: 600, y: 60), control1: CGPoint(x: 584, y: 0), control2: CGPoint(x: 600, y: 16))
        right.addLine(to: CGPoint(x: 600, y: 68))
        right.addCurve(to: CGPoint(x: 376, y: 292), control1: CGPoint(x: 600, y: 192), control2: CGPoint(x: 500, y: 292))
        right.addLine(to: CGPoint(x: 372, y: 292))
        right.addCurve(to: CGPoint(x: 308, y: 228), control1: CGPoint(x: 324, y: 292), control2: CGPoint(x: 308, y: 276))
        right.addLine(to: CGPoint(x: 308, y: 64))
        right.addCurve(to: CGPoint(x: 372, y: 0), control1: CGPoint(x: 308, y: 16), control2: CGPoint(x: 324, y: 0))
        right.closeSubpath()

        var down = CGAffineTransform(translationX: 0, y: 308)
        var mirror = CGAffineTransform(a: 1, b: 0, c: 0, d: -1, tx: 0, ty: 600)
        context.saveGState()
        context.translateBy(x: rect.minX, y: rect.maxY)
        context.scaleBy(x: rect.width / 600, y: -rect.height / 600)
        context.setFillColor(NSColor.black.cgColor)
        context.addPath(left)
        context.addPath(right)
        if let bottomLeft = left.copy(using: &down) { context.addPath(bottomLeft) }
        if let bottomRight = right.copy(using: &mirror) { context.addPath(bottomRight) }
        context.fillPath()
        context.restoreGState()
    }
}
