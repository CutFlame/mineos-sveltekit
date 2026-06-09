using Microsoft.Extensions.Configuration;
using MineOS.Application.Dtos;
using MineOS.Application.Interfaces;
using MineOS.Infrastructure.External;

namespace MineOS.Infrastructure.Services;

public sealed class VersionService : IVersionService
{
    private const string DefaultChannel = "Stable";

    private readonly GitHubReleasesClient _releasesClient;
    private readonly ISettingsService _settingsService;
    private readonly IConfiguration _configuration;

    public VersionService(
        GitHubReleasesClient releasesClient,
        ISettingsService settingsService,
        IConfiguration configuration)
    {
        _releasesClient = releasesClient;
        _settingsService = settingsService;
        _configuration = configuration;
    }

    public async Task<VersionInfo> GetVersionInfoAsync(CancellationToken cancellationToken)
    {
        var currentVersion =
            _configuration["MINEOS_VERSION"]
            ?? _configuration["MINEOS_IMAGE_TAG"]
            ?? "unknown";

        var channelSetting = await _settingsService.GetAsync(SettingsService.Keys.UpdateChannel, cancellationToken);
        var channel = string.IsNullOrWhiteSpace(channelSetting) ? DefaultChannel : channelSetting;

        var releases = await _releasesClient.GetReleasesAsync(cancellationToken);

        var includePrereleases = string.Equals(channel, "Preview", StringComparison.OrdinalIgnoreCase);
        var latest = releases
            .Where(r => includePrereleases || !r.Prerelease)
            .OrderByDescending(r => r.PublishedAt ?? DateTimeOffset.MinValue)
            .FirstOrDefault();

        if (latest == null)
        {
            return new VersionInfo(currentVersion, null, channel, false, null, null, null);
        }

        var updateAvailable = false;
        if (TryParseVersion(currentVersion, out var current)
            && TryParseVersion(latest.TagName, out var latestVersion))
        {
            updateAvailable = latestVersion > current;
        }

        return new VersionInfo(
            currentVersion,
            latest.TagName,
            channel,
            updateAvailable,
            latest.Name,
            latest.HtmlUrl,
            latest.PublishedAt);
    }

    internal static bool TryParseVersion(string? tag, out Version version)
    {
        version = new Version(0, 0);
        if (string.IsNullOrWhiteSpace(tag))
        {
            return false;
        }

        var normalized = tag.Trim();
        if (normalized.StartsWith('v') || normalized.StartsWith('V'))
        {
            normalized = normalized[1..];
        }

        var dashIndex = normalized.IndexOf('-');
        if (dashIndex >= 0)
        {
            normalized = normalized[..dashIndex];
        }

        return Version.TryParse(normalized, out version!);
    }
}
