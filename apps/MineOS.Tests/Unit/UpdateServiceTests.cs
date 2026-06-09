using MineOS.Infrastructure.Services;

namespace MineOS.Tests.Unit;

public class UpdateServiceTests
{
    [Theory]
    [InlineData("Data Source=./data/mineos.db", "./data")]
    [InlineData("Data Source=/app/data/mineos.db", "/app/data")]
    [InlineData("Data Source=./data/mineos.db;Cache=Shared", "./data")]
    public void ResolveDataDirectory_ReturnsDirectoryOfDataSource(string connectionString, string expected)
    {
        var result = UpdateService.ResolveDataDirectory(connectionString);
        Assert.Equal(NormalizeSeparators(expected), NormalizeSeparators(result));
    }

    [Theory]
    [InlineData("garbage")]
    [InlineData("")]
    [InlineData(null)]
    public void ResolveDataDirectory_FallsBackToData_ForUnparseable(string? connectionString)
    {
        var result = UpdateService.ResolveDataDirectory(connectionString);
        Assert.Equal("data", result);
    }

    private static string NormalizeSeparators(string value) => value.Replace('\\', '/');
}
