using System.Net.Http.Json;
using System.Text.Json;
using System.Text.Json.Serialization;
using Microsoft.Extensions.Caching.Memory;
using Microsoft.Extensions.Logging;

namespace MineOS.Infrastructure.External;

public sealed class GitHubReleasesClient
{
    private const string ReleasesPath = "repos/freeman412/mineos-sveltekit/releases";
    private const string CacheKey = "github:releases";
    private static readonly TimeSpan CacheDuration = TimeSpan.FromHours(1);

    private static readonly JsonSerializerOptions JsonOptions = new()
    {
        PropertyNameCaseInsensitive = true
    };

    private readonly HttpClient _httpClient;
    private readonly IMemoryCache _cache;
    private readonly ILogger<GitHubReleasesClient> _logger;

    public GitHubReleasesClient(
        HttpClient httpClient,
        IMemoryCache cache,
        ILogger<GitHubReleasesClient> logger)
    {
        _httpClient = httpClient;
        _cache = cache;
        _logger = logger;
    }

    public async Task<IReadOnlyList<GitHubRelease>> GetReleasesAsync(CancellationToken cancellationToken)
    {
        if (_cache.TryGetValue(CacheKey, out IReadOnlyList<GitHubRelease>? cached) && cached != null)
        {
            return cached;
        }

        try
        {
            using var request = new HttpRequestMessage(HttpMethod.Get, ReleasesPath);
            request.Headers.Accept.ParseAdd("application/vnd.github+json");
            request.Headers.UserAgent.ParseAdd("MineOS/1.0");

            using var response = await _httpClient.SendAsync(request, cancellationToken);

            if (!response.IsSuccessStatusCode)
            {
                _logger.LogWarning(
                    "GitHub releases API returned {StatusCode} for {Path}",
                    response.StatusCode,
                    ReleasesPath);
                return Array.Empty<GitHubRelease>();
            }

            var releases = await response.Content.ReadFromJsonAsync<List<GitHubRelease>>(
                JsonOptions,
                cancellationToken);

            var result = (releases ?? new List<GitHubRelease>())
                .Where(r => !r.Draft)
                .ToList();

            _cache.Set(CacheKey, (IReadOnlyList<GitHubRelease>)result, CacheDuration);

            return result;
        }
        catch (HttpRequestException ex)
        {
            _logger.LogWarning(ex, "Failed to fetch releases from GitHub API");
            return Array.Empty<GitHubRelease>();
        }
        catch (JsonException ex)
        {
            _logger.LogWarning(ex, "Failed to parse GitHub releases API response");
            return Array.Empty<GitHubRelease>();
        }
    }
}

public sealed record GitHubRelease(
    [property: JsonPropertyName("tag_name")] string TagName,
    [property: JsonPropertyName("name")] string? Name,
    [property: JsonPropertyName("html_url")] string? HtmlUrl,
    [property: JsonPropertyName("prerelease")] bool Prerelease,
    [property: JsonPropertyName("published_at")] DateTimeOffset? PublishedAt,
    [property: JsonPropertyName("draft")] bool Draft);
