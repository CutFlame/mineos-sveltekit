namespace MineOS.Application.Dtos;

// Shared between BungeeCord and Waterfall — they use the same config.yml schema.
// Waterfall extends BungeeCord with a few extra fields (proxy_protocol, etc.)
// which we round-trip but do not surface in the editor.
public record BungeeConfigDto(
    bool Exists,
    // top-level
    bool OnlineMode,
    bool IpForward,
    int PlayerLimit,
    int Timeout,
    int NetworkCompressionThreshold,
    bool ForgeSupport,
    bool LogCommands,
    bool LogPings,
    int ConnectionThrottle,
    int ConnectionThrottleLimit,
    // first listener (BungeeCord supports multiple but the editor exposes #0;
    // any additional listeners in config.yml are preserved on round-trip)
    string Host,
    string Motd,
    int MaxPlayers,
    bool QueryEnabled,
    int QueryPort,
    bool PingPassthrough,
    bool ForceDefaultServer,
    string TabList,
    bool ProxyProtocol,
    List<string> Priorities,
    Dictionary<string, string> ForcedHosts, // BungeeCord supports a single server per host (not a list).
    // backends
    Dictionary<string, BungeeBackendDto> Servers);

public record BungeeBackendDto(
    string Address,
    string Motd,
    bool Restricted);
