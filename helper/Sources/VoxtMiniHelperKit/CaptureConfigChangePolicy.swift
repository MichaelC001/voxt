import Foundation

/// Pure decision logic for AVAudioEngine device selection and
/// AVAudioEngineConfigurationChange recovery. Kept in VoxtMiniHelperKit so
/// unit tests can verify every transition without Core Audio or a microphone.
public struct CaptureConfigChangePolicy: Sendable, Equatable {
    public enum Action: Sendable, Equatable {
        /// The active default device disappeared; rebuild on the new default.
        case restartDeviceLost
        /// The explicitly selected device disappeared; end the capture.
        case endDeviceLost
        /// Reconfigure the existing AVAudioEngine in place (remove tap,
        /// stop if running, refresh format & resampler, reinstall tap,
        /// prepare & start) without destroying the engine or re-setting
        /// kAudioOutputUnitProperty_CurrentDevice.
        case reconfigureInPlace
        /// Too many consecutive zero-frame configuration changes on an
        /// explicit device: fall back once to the system default input.
        case fallbackToDefault
        /// Too many consecutive zero-frame configuration changes (already on
        /// default or already fell back): stop looping and end the capture.
        case abortNoAudio
    }

    public enum FailureAction: Sendable, Equatable {
        /// Rebuild the engine once (falling back to default when toDefault is true).
        case restart(toDefault: Bool)
        /// Retry budget exhausted: stop looping and end the capture.
        case abortNoAudio
    }

    /// Maximum consecutive configuration changes without any audio callback
    /// that may be handled by in-place reconfiguration before falling back
    /// or aborting.
    public let maxZeroFrameChanges: Int

    /// Consecutive configuration changes observed since the last audio
    /// callback (or since the capture started).
    public private(set) var zeroFrameChanges: Int = 0

    /// Whether this capture has already fallen back to the default input
    /// due to configuration change / in-place start failure.
    public private(set) var fellBackToDefault: Bool = false

    /// Number of full engine rebuilds performed after an in-place
    /// reconfiguration threw or found an unusable format (since last audio).
    public private(set) var rebuildsAfterFailure: Int = 0

    public init(maxZeroFrameChanges: Int = 3) {
        self.maxZeroFrameChanges = max(0, maxZeroFrameChanges)
    }

    /// Resolve one engine attempt from a fresh device list. Only the
    /// candidate needs a Core Audio stream configuration read, not every
    /// speaker and microphone attached to the Mac.
    public static func inputDevice(requestedUID: String?, devices: [UInt32], defaultDevice: UInt32,
                                   uid: (UInt32) -> String?, hasInput: (UInt32) -> Bool) -> UInt32? {
        if let requestedUID {
            return devices.first { uid($0) == requestedUID && hasInput($0) }
        }
        guard defaultDevice != 0, devices.contains(defaultDevice), hasInput(defaultDevice) else { return nil }
        return defaultDevice
    }

    /// Returns true only when an explicit device UID was requested and
    /// resolves to a device different from the current system default input.
    /// Setting kAudioOutputUnitProperty_CurrentDevice when the device is
    /// already the default is unnecessary and can trigger spurious
    /// AVAudioEngineConfigurationChange notifications.
    public static func shouldSetCurrentDevice(requestedUID: String?, resolvedDevice: UInt32, defaultDevice: UInt32) -> Bool {
        guard requestedUID != nil else { return false }
        return resolvedDevice != defaultDevice
    }

    /// Called when the audio tap delivers a real audio buffer callback.
    /// Resets the zero-frame counters so legitimate later format changes
    /// during a recording still recover in place.
    public mutating func recordAudioCallback() {
        zeroFrameChanges = 0
        rebuildsAfterFailure = 0
    }

    /// Decides how to handle an AVAudioEngineConfigurationChange notification
    /// for the active engine.
    public mutating func onConfigurationChange(deviceAlive: Bool, usingDefault: Bool) -> Action {
        if !deviceAlive {
            return usingDefault ? .restartDeviceLost : .endDeviceLost
        }
        zeroFrameChanges += 1
        if zeroFrameChanges <= maxZeroFrameChanges {
            return .reconfigureInPlace
        }
        if !usingDefault && !fellBackToDefault {
            fellBackToDefault = true
            zeroFrameChanges = 0
            return .fallbackToDefault
        }
        return .abortNoAudio
    }

    /// Decides how to recover when an in-place reconfiguration cannot obtain
    /// a usable format or engine.start() throws. Bounded so it cannot loop.
    public mutating func onInPlaceReconfigureFailure(usingDefault: Bool) -> FailureAction {
        if !usingDefault && !fellBackToDefault {
            fellBackToDefault = true
            zeroFrameChanges = 0
            return .restart(toDefault: true)
        }
        if usingDefault && rebuildsAfterFailure < 1 {
            rebuildsAfterFailure += 1
            return .restart(toDefault: true)
        }
        return .abortNoAudio
    }
}
