using MineOS.Application.Dtos;

namespace MineOS.Application.Interfaces;

/// <summary>
/// Service for triggering MineOS self-updates by handing off to a host-side CLI watcher via marker files.
/// </summary>
public interface IUpdateService
{
    /// <summary>
    /// Write an update-request marker (and initial pending status) for the host-side watcher to pick up.
    /// </summary>
    Task<UpdateStatus> RequestUpdateAsync(string requestedBy, CancellationToken cancellationToken);

    /// <summary>
    /// Read the current update status written by this API or the host-side watcher.
    /// </summary>
    Task<UpdateStatus> GetStatusAsync(CancellationToken cancellationToken);
}
