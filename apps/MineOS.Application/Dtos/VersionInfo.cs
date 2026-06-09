namespace MineOS.Application.Dtos;

public record VersionInfo(
    string CurrentVersion,
    string? LatestVersion,
    string Channel,
    bool UpdateAvailable,
    string? ReleaseName,
    string? ReleaseUrl,
    DateTimeOffset? PublishedAt
);
