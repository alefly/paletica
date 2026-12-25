using System.Reflection;
namespace PaleticaStudio.Core;

public sealed class RecipeCatalog
{
    readonly List<Recipe> rows=[];
    public IReadOnlyList<Recipe> Rows=>rows;
    public List<Recipe> Imported { get; }=[];
    public RecipeCatalog()
    {
        var assembly=Assembly.GetExecutingAssembly();
        foreach(var name in assembly.GetManifestResourceNames().Where(n=>n.StartsWith("Recipes.")).Order())
        {
            using var stream=assembly.GetManifestResourceStream(name)!;
            using var reader=new StreamReader(stream,Encoding.UTF8,true);
            rows.AddRange(ParseCsv(reader.ReadToEnd(),name[8..]));
        }
        if(rows.Count==0)throw new InvalidOperationException("Не найдены встроенные таблицы рецептов.");
        if(rows.Any(r=>PaintMixer.MixHex(r.Pigments,r.Portions)!=r.Hex))throw new InvalidOperationException("Расчёт смешивания не совпадает с исходными таблицами.");
    }
    public List<Recipe> Eligible(int number)
    {
        var rule=Difficulty.For(number);
        return rows.Concat(PaintMixer.Candidates).Where(r=>rule.Allows(r,number)).GroupBy(r=>r.Hex).Select(g=>g.OrderBy(r=>r.Pigments.Length).ThenBy(r=>r.Portions.Sum()).First()).ToList();
    }
    public void Import(IEnumerable<Recipe> values)
    {
        var list=values.ToList();foreach(var r in list)Validate(r);
        var keys=rows.Select(Key).ToHashSet();
        foreach(var r in list)if(keys.Add(Key(r))){rows.Add(r);Imported.Add(r);}
    }
    public bool Contains(Recipe recipe)
    {
        if(rows.Any(r=>Key(r)==Key(recipe)))return true;
        if(recipe.Source!=PaintMixer.Source)return false;
        try{Validate(recipe);return PaintMixer.MixHex(recipe.Pigments,recipe.Portions)==recipe.Hex;}catch(ArgumentException){return false;}catch(FormatException){return false;}
    }
    public List<Recipe> ProjectRecipes(IEnumerable<Swatch> palette)=>Imported.Concat(palette.Select(s=>s.Recipe).Where(r=>r.Source==PaintMixer.Source)).DistinctBy(Key).ToList();
    static string Key(Recipe r)=>r.Hex+"|"+string.Join(' ',r.Pigments)+"|"+string.Join(' ',r.Portions);
    public static void Validate(Recipe r)
    {
        if(ColourScience.Normalise(r.Hex)!=r.Hex)throw new FormatException("Неверный HEX в рецепте.");
        if(r.Pigments.Length<2||r.Pigments.Length>5||r.Pigments.Length!=r.Portions.Length||r.Pigments.Distinct().Count()!=r.Pigments.Length||r.Pigments.Any(p=>!PigmentNames.All.ContainsKey(p))||r.Portions.Any(x=>x<1)||r.Portions.Sum()>30)
            throw new FormatException($"Неверный рецепт {r.Hex}: нужны 2–5 разных известных пигментов, положительные порции, сумма до 30.");
    }
    public static List<Recipe> ParseCsv(string text,string source)
    {
        var first=text.Split('\n')[0];var delimiter=first.Count(c=>c==';')>first.Count(c=>c==',')?';':',';
        var records=new List<string[]>();var cells=new List<string>();var cell=new StringBuilder();bool quoted=false;
        for(int i=0;i<text.Length;i++)
        {
            var c=text[i];
            if(c=='"'){if(quoted&&i+1<text.Length&&text[i+1]=='"'){cell.Append('"');i++;}else quoted=!quoted;}
            else if(!quoted&&c==delimiter){cells.Add(cell.ToString().Trim());cell.Clear();}
            else if(!quoted&&(c=='\r'||c=='\n')){if(c=='\r'&&i+1<text.Length&&text[i+1]=='\n')i++;cells.Add(cell.ToString().Trim());cell.Clear();if(cells.Any(x=>x.Length>0))records.Add(cells.ToArray());cells.Clear();}
            else cell.Append(c);
        }
        if(quoted)throw new FormatException("Незакрытые кавычки в CSV.");
        cells.Add(cell.ToString().Trim());if(cells.Any(x=>x.Length>0))records.Add(cells.ToArray());
        if(records.Count<2)throw new FormatException("В CSV нет строк с рецептами.");
        var header=records[0].Select(s=>s.Trim('\uFEFF').ToLowerInvariant()).ToArray();
        var ih=Array.IndexOf(header,"hex");var ip=Array.IndexOf(header,"pigments");var ir=Array.IndexOf(header,"recipe");
        if(ih<0||ip<0||ir<0)throw new FormatException("CSV должен содержать столбцы HEX, pigments, recipe.");
        var result=new List<Recipe>();
        for(int i=1;i<records.Count;i++)
        {
            var row=records[i];if(row.Length<=Math.Max(ih,Math.Max(ip,ir)))throw new FormatException($"Не хватает столбцов: строка {i+1}.");
            var pigments=row[ip].Split((char[]?)null,StringSplitOptions.RemoveEmptyEntries);
            var parts=row[ir].Split((char[]?)null,StringSplitOptions.RemoveEmptyEntries).Select(s=>int.Parse(s,CultureInfo.InvariantCulture)).ToArray();
            var recipe=new Recipe(ColourScience.Normalise(row[ih]),pigments,parts,Path.GetFileName(source),i+1);Validate(recipe);result.Add(recipe);
        }
        return result;
    }
}
