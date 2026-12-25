import QtQuick
import "SettingsSchema.js" as Schema

Column {
    id: root

    // ============================
    // Config
    // ============================

    required property var settings
    required property var tr

    // ============================
    // Main logic
    // ============================

    width: parent ? parent.width : 0
    spacing: 16

    ToggleSetting {
        settings: root.settings
        settingKey: Schema.keys.gpuMemoryPauseEnabled
        label: root.tr("settings.gpuMemory.pauseEnabled")
        description: root.tr("settings.gpuMemory.pauseEnabledDesc")
    }

    SlideReveal {
        shown: root.settings.value(Schema.keys.gpuMemoryPauseEnabled) === true

        RangeSetting {
            settings: root.settings
            settingKey: Schema.keys.gpuMemoryPauseThreshold
            label: root.tr("settings.gpuMemory.threshold")
            description: root.tr("settings.gpuMemory.thresholdDesc")
            from: Schema.gpuMemoryThresholdRange.min
            to: Schema.gpuMemoryThresholdRange.max
        }
    }
}
