using MineOS.Infrastructure.Services;

namespace MineOS.Tests.Unit;

public class VersionComparisonTests
{
    [Theory]
    [InlineData("v0.2.1", "0.2.1")]
    [InlineData("0.2.1", "0.2.1")]
    [InlineData("v0.3.0-beta.1", "0.3.0")]
    [InlineData("v1.2.3-rc.2", "1.2.3")]
    public void TryParseVersion_StripsPrefixAndSuffix(string tag, string expected)
    {
        var ok = VersionService.TryParseVersion(tag, out var version);
        Assert.True(ok);
        Assert.Equal(Version.Parse(expected), version);
    }

    [Theory]
    [InlineData("latest")]
    [InlineData("preview")]
    [InlineData("dev")]
    [InlineData("unknown")]
    [InlineData("")]
    [InlineData(null)]
    public void TryParseVersion_ReturnsFalse_ForUnparseable(string? tag)
    {
        var ok = VersionService.TryParseVersion(tag, out _);
        Assert.False(ok);
    }

    [Fact]
    public void TryParseVersion_NewerLatest_ComparesGreater()
    {
        Assert.True(VersionService.TryParseVersion("v0.3.0", out var latest));
        Assert.True(VersionService.TryParseVersion("v0.2.1", out var current));
        Assert.True(latest > current);
    }

    [Fact]
    public void TryParseVersion_SameVersion_NotGreater()
    {
        Assert.True(VersionService.TryParseVersion("v0.2.1", out var latest));
        Assert.True(VersionService.TryParseVersion("0.2.1", out var current));
        Assert.False(latest > current);
    }
}
