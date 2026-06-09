using MineOS.Application.Dtos;

namespace MineOS.Application.Interfaces;

/// <summary>
/// Service for reporting the current MineOS version and checking for available updates.
/// </summary>
public interface IVersionService
{
    /// <summary>
    /// Get the current version plus the latest available release on the configured update channel.
    /// </summary>
    Task<VersionInfo> GetVersionInfoAsync(CancellationToken cancellationToken);
}
